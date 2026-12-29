package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"reggie_take_ut/config"
	"reggie_take_ut/internal/global"
	"reggie_take_ut/internal/router"
)

// 这些测试会写入数据库，因此只在显式设置 REGGIE_TEST=1 且库名以 _test 结尾时运行。
// 用法见 README。
var srv *httptest.Server

func TestMain(m *testing.M) {
	if os.Getenv("REGGIE_TEST") != "1" {
		fmt.Println("未设置 REGGIE_TEST=1，跳过集成测试")
		os.Exit(0)
	}
	if err := os.Chdir("../.."); err != nil {
		log.Fatal(err)
	}
	if name := os.Getenv("REGGIE_DATABASE_MYSQL_DATASOURCE_DBNAME"); !strings.HasSuffix(name, "_test") {
		log.Fatalf("测试库名必须以 _test 结尾，当前为 %q", name)
	}
	if err := config.InitConfig(); err != nil {
		log.Fatal(err)
	}
	srv = httptest.NewServer(router.New())
	code := m.Run()
	srv.Close()
	os.Exit(code)
}

type client struct {
	t *testing.T
	c *http.Client
}

type result struct {
	Code int
	Msg  string
	Data json.RawMessage
}

func newClient(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t, &http.Client{Jar: jar}}
}

func (c *client) do(method, path, body string) result {
	c.t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out result
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		c.t.Fatalf("%s %s: HTTP %d %v", method, path, res.StatusCode, err)
	}
	return out
}

func (c *client) ok(method, path, body string, into any) {
	c.t.Helper()
	r := c.do(method, path, body)
	if r.Code != 1 {
		c.t.Fatalf("%s %s 失败: %s", method, path, r.Msg)
	}
	if into != nil {
		if err := json.Unmarshal(r.Data, into); err != nil {
			c.t.Fatalf("%s %s: %v\n%s", method, path, err, r.Data)
		}
	}
}

func (c *client) fails(method, path, body, msg string) {
	c.t.Helper()
	if r := c.do(method, path, body); r.Code != 0 || !strings.Contains(r.Msg, msg) {
		c.t.Fatalf("%s %s: 期望错误 %q，得到 %d %q", method, path, msg, r.Code, r.Msg)
	}
}

func admin(t *testing.T) *client {
	c := newClient(t)
	c.ok("POST", "/employee/login", `{"username":"admin","password":"123456"}`, nil)
	return c
}

// syncBuffer 截获日志以读取验证码
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

var phoneSeq = time.Now().UnixNano() / 1000 % 1e8

func sendCode(c *client) (phone, code string) {
	c.t.Helper()
	phoneSeq++
	phone = fmt.Sprintf("139%08d", phoneSeq%1e8)
	var buf syncBuffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	c.ok("POST", "/user/sendMsg", `{"phone":"`+phone+`"}`, nil)
	m := regexp.MustCompile(phone + `，验证码 (\d{6})`).FindStringSubmatch(buf.String())
	if m == nil {
		c.t.Fatal("日志中没有验证码")
	}
	return phone, m[1]
}

func customer(t *testing.T) *client {
	c := newClient(t)
	phone, code := sendCode(c)
	c.ok("POST", "/user/login", fmt.Sprintf(`{"phone":%q,"code":%q}`, phone, code), nil)
	return c
}

func unique(s string) string { return fmt.Sprintf("%s%d", s, time.Now().UnixNano()) }

type obj = map[string]any
type page struct {
	Records      []obj
	Total, Pages int
}

func findBy(list []obj, k, v string) obj {
	for _, o := range list {
		if o[k] == v {
			return o
		}
	}
	return nil
}

const (
	dishCategory    = "1397844263642378242" // 湘菜
	setmealCategory = "1413386191767674881"
	seedDish        = "1397849739276890114" // 辣子鸡 78 元，有口味
	seedSetmeal     = "1415580119015145474" // 40 元
	address         = `{"consignee":"测试","phone":"13800138000","sex":"1","detail":"测试路1号","label":"家"}`
)

func TestAccessControl(t *testing.T) {
	anon, emp, user := newClient(t), admin(t), customer(t)
	for _, p := range []string{"/employee/page?page=1&pageSize=10", "/order/page", "/dish/page", "/shoppingCart/list", "/category/list"} {
		anon.fails("GET", p, "", "未登录")
	}
	for _, p := range []string{"/employee/page", "/employee/1", "/order/page", "/setmeal/page"} {
		user.fails("GET", p, "", "未登录")
	}
	user.fails("PUT", "/order", `{"id":"1","status":4}`, "未登录")
	emp.fails("GET", "/shoppingCart/list", "", "未登录")
	emp.ok("GET", "/category/list", "", nil)
	user.ok("GET", "/category/list", "", nil)

	emp.ok("POST", "/employee/logout", "", nil)
	emp.fails("GET", "/employee/page", "", "未登录")
	user.ok("POST", "/user/loginout", "", nil)
	user.fails("GET", "/shoppingCart/list", "", "未登录")
}

func TestEmployee(t *testing.T) {
	c := admin(t)
	newClient(t).fails("POST", "/employee/login", `{"username":"admin","password":"bad"}`, "用户名或密码错误")
	c.fails("PUT", "/employee", `{"id":"1","status":0}`, "不能禁用当前登录的账号")

	name := unique("u")
	c.ok("POST", "/employee", fmt.Sprintf(`{"username":%q,"name":%q,"phone":"13800138000","sex":"1","idNumber":"110101199001010047"}`, name, name), nil)
	c.fails("POST", "/employee", fmt.Sprintf(`{"username":%q,"name":"x"}`, name), "用户名已存在")

	r := c.do("GET", "/employee/page?page=1&pageSize=5&name="+name, "")
	if strings.Contains(string(r.Data), "password") {
		t.Error("响应中包含密码")
	}
	var p page
	c.ok("GET", "/employee/page?page=1&pageSize=5&name="+name, "", &p)
	if p.Total != 1 || p.Pages != 1 {
		t.Fatalf("筛选后总数应为 1: %+v", p)
	}
	id := p.Records[0]["id"].(string)

	c.ok("PUT", "/employee", `{"id":"`+id+`","status":0}`, nil)
	login := fmt.Sprintf(`{"username":%q,"password":"123456"}`, name)
	newClient(t).fails("POST", "/employee/login", login, "账号已禁用")
	c.ok("PUT", "/employee", `{"id":"`+id+`","status":1}`, nil)
	newClient(t).ok("POST", "/employee/login", login, nil)

	var e obj
	c.ok("GET", "/employee/"+id, "", &e)
	if e["idNumber"] != "110101199001010047" || e["name"] != name {
		t.Errorf("启停用改动了其他字段: %v", e)
	}
	c.fails("PUT", "/employee", `{"id":"999","name":"x"}`, "未找到该员工")
}

func TestCategory(t *testing.T) {
	c := admin(t)
	name := unique("分类")
	c.ok("POST", "/category", fmt.Sprintf(`{"name":%q,"type":"1","sort":"99"}`, name), nil) // 页面提交的是字符串
	c.fails("POST", "/category", fmt.Sprintf(`{"name":%q,"type":"1","sort":"1"}`, name), "已存在")
	var list []obj
	c.ok("GET", "/category/list?type=1", "", &list)
	got := findBy(list, "name", name)
	if got == nil || got["type"] != 1.0 { // 移动端用 type === 1 判断
		t.Fatalf("分类有误: %v", got)
	}
	id := got["id"].(string)
	c.ok("PUT", "/category", fmt.Sprintf(`{"id":%q,"name":%q,"sort":5}`, id, name), nil) // 只改排序
	c.ok("GET", "/category/"+id, "", &got)
	if got["sort"] != 5.0 || got["type"] != 1.0 {
		t.Errorf("修改后有误: %v", got)
	}
	c.ok("DELETE", "/category?ids="+id, "", nil)
	c.fails("GET", "/category/"+id, "", "分类不存在")
	c.fails("DELETE", "/category?ids="+dishCategory, "", "关联了菜品")
	c.fails("DELETE", "/category?ids="+setmealCategory, "", "关联了套餐")
	var p page
	c.ok("GET", "/category/page?page=1&pageSize=3", "", &p)
	if len(p.Records) != 3 {
		t.Errorf("pageSize 未生效: %d", len(p.Records))
	}
}

func TestDishAndSetmeal(t *testing.T) {
	c := admin(t)
	name := unique("菜")
	body := func(id, desc string) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"categoryId":%q,"price":1998.9999999999998,"code":"","image":"a.jpg","description":%q,"status":1,
			"flavors":[{"name":"辣度","value":"[\"不辣\",\"微辣\"]","showOption":false},{"name":"","value":"[]"}]}`, id, name, dishCategory, desc)
	}
	c.ok("POST", "/dish", body("", "好吃"), nil)
	c.fails("POST", "/dish", body("", ""), "已存在")
	c.fails("POST", "/dish", strings.Replace(body("", ""), dishCategory, setmealCategory, 1), "正确的分类")

	var list []obj
	c.ok("GET", "/dish/list?name="+url.QueryEscape(name), "", &list)
	if len(list) != 1 || list[0]["price"] != 1999.0 || len(list[0]["flavors"].([]any)) != 1 {
		t.Fatalf("菜品有误: %v", list)
	}
	id := list[0]["id"].(string)

	c.fails("DELETE", "/dish?ids="+id, "", "正在售卖")
	c.ok("POST", "/dish/status/0?ids="+id, "", nil)
	c.ok("PUT", "/dish", body(id, ""), nil)
	var d obj
	c.ok("GET", "/dish/"+id, "", &d)
	if d["status"] != 0.0 || d["description"] != "" || len(d["flavors"].([]any)) != 1 {
		t.Fatalf("编辑后有误: %v", d)
	}

	// 没有口味的菜品也必须输出 []，套餐则不能有 flavors
	c.ok("GET", "/dish/list", "", &list)
	for _, x := range list {
		if _, ok := x["flavors"].([]any); !ok {
			t.Fatalf("flavors 不是数组: %v", x)
		}
	}
	var meals []obj
	c.ok("GET", "/setmeal/list?categoryId="+setmealCategory+"&status=1", "", &meals)
	if _, ok := meals[0]["flavors"]; ok {
		t.Error("套餐不应包含 flavors")
	}

	sm := unique("套餐")
	create := fmt.Sprintf(`{"name":%q,"categoryId":%q,"price":5000,"image":"b.jpg","status":1,"setmealDishes":[{"copies":2,"dishId":%q,"name":%q,"price":1999}]}`, sm, setmealCategory, id, name)
	c.ok("POST", "/setmeal", create, nil)
	c.fails("POST", "/setmeal", create, "已存在")
	var p page
	c.ok("GET", "/setmeal/page?page=1&pageSize=10&name="+url.QueryEscape(sm), "", &p)
	if len(p.Records) != 1 || p.Records[0]["categoryName"] == "" {
		t.Fatalf("套餐分页有误: %+v", p)
	}
	sid := p.Records[0]["id"].(string)
	c.fails("DELETE", "/dish?ids="+id, "", "套餐关联")

	var full obj
	c.ok("PUT", "/setmeal", strings.Replace(strings.Replace(create, `{"name"`, `{"id":"`+sid+`","name"`, 1), `"copies":2`, `"copies":3`, 1), nil)
	c.ok("GET", "/setmeal/"+sid, "", &full)
	if n := len(full["setmealDishes"].([]any)); n != 1 {
		t.Fatalf("套餐菜品数应为 1，得到 %d", n)
	}
	var dishes []obj
	c.ok("GET", "/setmeal/dish/"+sid, "", &dishes)
	if len(dishes) != 1 || dishes[0]["copies"] != 3.0 || dishes[0]["image"] != "a.jpg" {
		t.Fatalf("套餐详情有误: %v", dishes)
	}
	c.fails("DELETE", "/setmeal?ids="+sid, "", "正在售卖")
	c.ok("POST", "/setmeal/status/0?ids="+sid, "", nil)
	c.ok("DELETE", "/setmeal?ids="+sid, "", nil)
	c.ok("DELETE", "/dish?ids="+id, "", nil)
}

func TestMenuCache(t *testing.T) {
	c := admin(t)
	list := func(path string) (out []obj) {
		c.ok("GET", path, "", &out)
		return
	}
	dishes, meals := "/dish/list?categoryId="+dishCategory, "/setmeal/list?categoryId="+setmealCategory
	before := list(dishes)
	if d := findBy(before, "id", seedDish); d == nil {
		t.Fatal("缺少种子菜品")
	}

	// 绕过接口改库，列表不变说明命中了缓存
	rename := func(name string) {
		if err := global.DB.Exec("UPDATE dish SET name = ? WHERE id = ?", name, seedDish).Error; err != nil {
			t.Fatal(err)
		}
	}
	rename("改名")
	defer func() { rename("辣子鸡"); c.ok("POST", "/dish/status/1?ids="+seedDish, "", nil) }()
	after := list(dishes)
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Error("未命中缓存，或缓存内容与直接查库不一致")
	}

	// 通过接口修改后立即生效
	c.ok("POST", "/dish/status/0?ids="+seedDish, "", nil)
	if findBy(list(dishes), "id", seedDish) != nil {
		t.Error("停售后菜品仍在列表中")
	}
	list(meals)
	c.ok("POST", "/setmeal/status/0?ids="+seedSetmeal, "", nil)
	if findBy(list(meals), "id", seedSetmeal) != nil {
		t.Error("停售后套餐仍在列表中")
	}
	c.ok("POST", "/setmeal/status/1?ids="+seedSetmeal, "", nil)
	if findBy(list(meals), "id", seedSetmeal) == nil {
		t.Error("起售后套餐未出现")
	}
}

func TestSMSFailure(t *testing.T) {
	c, send := newClient(t), global.SendSMS
	defer func() { global.SendSMS = send }()
	global.SendSMS = func(context.Context, string, string) error { return errors.New("模拟故障") }
	c.fails("POST", "/user/sendMsg", `{"phone":"13600000001"}`, "发送失败")
	global.SendSMS = send
	c.ok("POST", "/user/sendMsg", `{"phone":"13600000001"}`, nil) // 失败后可立即重试
}

func TestLoginCode(t *testing.T) {
	c := newClient(t)
	c.fails("POST", "/user/sendMsg", `{"phone":"123"}`, "不合法")
	c.fails("POST", "/user/login", `{"phone":"13700000000","code":"1"}`, "已失效")
	phone, code := sendCode(c)
	c.fails("POST", "/user/sendMsg", `{"phone":"`+phone+`"}`, "过于频繁")
	for i := 0; i < 5; i++ {
		c.fails("POST", "/user/login", fmt.Sprintf(`{"phone":%q,"code":"x"}`, phone), "验证码错误")
	}
	c.fails("POST", "/user/login", fmt.Sprintf(`{"phone":%q,"code":%q}`, phone, code), "次数过多")

	phone, code = sendCode(c)
	login := fmt.Sprintf(`{"phone":%q,"code":%q}`, phone, code)
	c.ok("POST", "/user/login", login, nil)
	c.fails("POST", "/user/login", login, "已失效") // 只能使用一次
}

func TestOrderFlow(t *testing.T) {
	emp, u, other := admin(t), customer(t), customer(t)

	u.fails("GET", "/addressBook/default", "", "没有找到")
	var a1, a2 obj
	u.ok("POST", "/addressBook", address, &a1)
	u.ok("POST", "/addressBook", address, &a2)
	if a1["isDefault"] != 1.0 || a2["isDefault"] != 0.0 {
		t.Fatalf("默认地址有误: %v %v", a1["isDefault"], a2["isDefault"])
	}
	id1, id2 := a1["id"].(string), a2["id"].(string)
	other.fails("GET", "/addressBook/"+id1, "", "没有找到")
	other.fails("PUT", "/addressBook/default", `{"id":"`+id1+`"}`, "没有找到")
	other.ok("DELETE", "/addressBook?ids="+id1, "", nil) // 不会删除别人的地址
	u.ok("PUT", "/addressBook/default", `{"id":"`+id2+`"}`, nil)
	var def obj
	u.ok("GET", "/addressBook/default", "", &def)
	if def["id"] != id2 {
		t.Fatal("默认地址未切换")
	}

	submit := `{"remark":"少放辣","payMethod":1,"addressBookId":"` + id2 + `"}`
	u.fails("POST", "/order/submit", submit, "购物车为空")

	// 伪造的金额不生效；并发点击不会产生重复记录
	add := `{"dishId":"` + seedDish + `","dishFlavor":"不要葱","amount":0.01,"name":"x"}`
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := u.do("POST", "/shoppingCart/add", add); r.Code != 1 {
				t.Errorf("加购失败: %s", r.Msg)
			}
		}()
	}
	wg.Wait()
	var row obj
	u.ok("POST", "/shoppingCart/sub", `{"dishId":"`+seedDish+`"}`, &row)
	if row["number"] != 4.0 || row["amount"] != 78.0 {
		t.Fatalf("购物车有误: %v", row)
	}
	u.ok("POST", "/shoppingCart/add", `{"setmealId":"`+seedSetmeal+`"}`, &row)
	u.ok("POST", "/shoppingCart/sub", `{"setmealId":"`+seedSetmeal+`"}`, &row)
	if row["number"] != 0.0 {
		t.Fatalf("减到 0 时应返回 0: %v", row)
	}
	u.ok("POST", "/shoppingCart/add", `{"setmealId":"`+seedSetmeal+`"}`, nil)
	var cart []obj
	u.ok("GET", "/shoppingCart/list", "", &cart)
	if len(cart) != 2 || cart[1]["dishId"] != nil {
		t.Fatalf("购物车有误: %v", cart)
	}

	other.fails("POST", "/order/submit", submit, "购物车为空")
	u.fails("POST", "/order/submit", `{"addressBookId":"1"}`, "地址信息有误")

	// 并发提交只生成一个订单
	var success int32
	var mu sync.Mutex
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if u.do("POST", "/order/submit", submit).Code == 1 {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if success != 1 {
		t.Fatalf("成功下单次数 = %d", success)
	}

	var p page
	u.ok("GET", "/order/userPage?page=1&pageSize=5", "", &p)
	o := p.Records[0]
	if p.Total != 1 || p.Pages != 1 || o["amount"] != 352.0 || o["status"] != 2.0 || len(o["orderDetails"].([]any)) != 2 {
		t.Fatalf("订单有误: %+v", p)
	}
	oid := o["id"].(string)

	from := url.QueryEscape(time.Now().Add(-time.Hour).Format(time.DateTime))
	to := url.QueryEscape(time.Now().Add(time.Hour).Format(time.DateTime))
	emp.ok("GET", "/order/page?page=1&pageSize=10&number="+oid+"&beginTime="+from+"&endTime="+to, "", &p)
	if p.Total != 1 || p.Records[0]["userName"] != "测试" {
		t.Fatalf("管理端查询有误: %+v", p)
	}
	emp.ok("GET", "/order/page?number="+oid+"&beginTime="+to, "", &p)
	if p.Total != 0 {
		t.Fatal("时间筛选未生效")
	}
	var details []obj
	emp.ok("GET", "/orderDetail/"+oid, "", &details)
	if len(details) != 2 {
		t.Fatalf("明细有误: %v", details)
	}

	emp.fails("PUT", "/order", `{"id":"`+oid+`","status":4}`, "状态已变更") // 不能跳过派送
	emp.ok("PUT", "/order", `{"id":"`+oid+`","status":3}`, nil)
	emp.fails("PUT", "/order", `{"id":"`+oid+`","status":5}`, "状态已变更")
	emp.ok("PUT", "/order", `{"id":"`+oid+`","status":4}`, nil)

	other.fails("POST", "/order/again", `{"id":"`+oid+`"}`, "订单不存在")
	u.ok("POST", "/order/again", `{"id":"`+oid+`"}`, nil)
	u.ok("GET", "/shoppingCart/list", "", &cart)
	if len(cart) != 2 || cart[0]["number"] != 4.0 || cart[0]["dishFlavor"] != "不要葱" {
		t.Fatalf("再来一单有误: %v", cart)
	}

	// 加购后停售的商品不能下单
	emp.ok("POST", "/setmeal/status/0?ids="+seedSetmeal, "", nil)
	defer emp.ok("POST", "/setmeal/status/1?ids="+seedSetmeal, "", nil)
	u.fails("POST", "/order/submit", submit, "已停售")
	u.ok("DELETE", "/shoppingCart/clean", "", nil)
	u.ok("GET", "/shoppingCart/list", "", &cart)
	if len(cart) != 0 {
		t.Fatal("购物车未清空")
	}
}

func upload(c *client, filename string, data []byte) result {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	f, _ := w.CreateFormFile("file", filename)
	_, _ = f.Write(data)
	_ = w.Close()
	res, err := c.c.Post(srv.URL+"/common/upload", w.FormDataContentType(), &b)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out result
	_ = json.NewDecoder(res.Body).Decode(&out)
	return out
}

func TestFiles(t *testing.T) {
	status := func(name string) int {
		res, err := http.Get(srv.URL + "/common/download?name=" + url.QueryEscape(name))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if s := status("f966a38e-0780-40be-bb52-5699d13cb3d9.jpg"); s != 200 {
		t.Errorf("种子图片: %d", s)
	}
	for _, n := range []string{"../../config/config.yml", "../db_reggie.sql", "..", ".", "", "/etc/hosts", `..\x`} {
		if s := status(n); s != 404 {
			t.Errorf("%q 应返回 404，得到 %d", n, s)
		}
	}

	c := admin(t)
	png := []byte("\x89PNG\r\n\x1a\n0000")
	r := upload(c, "../../a.png", png)
	var name string
	if err := json.Unmarshal(r.Data, &name); err != nil || r.Code != 1 {
		t.Fatalf("上传失败: %+v", r)
	}
	defer os.Remove(filepath.Join("static/images", name))
	if s := status(name); s != 200 {
		t.Errorf("上传后无法下载: %d", s)
	}
	if r := upload(c, "a.png", []byte("<html><script>")); r.Code != 0 {
		t.Error("伪装的图片应被拒绝")
	}
	if r := upload(c, "a.png", append(png, make([]byte, 2<<20)...)); r.Code != 0 || !strings.Contains(r.Msg, "2MB") {
		t.Errorf("超大图片应被拒绝: %+v", r)
	}
	if r := upload(newClient(t), "a.png", png); r.Msg != "未登录" {
		t.Errorf("匿名上传应被拒绝: %+v", r)
	}
}
