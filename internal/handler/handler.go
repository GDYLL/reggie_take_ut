// Package handler 实现各接口的业务逻辑。
package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"reggie_take_ut/internal/model"
	"reggie_take_ut/pkg/common"
	"reggie_take_ut/pkg/types"
)

// Func 是业务处理函数：返回的数据或错误由 ServeHTTP 统一转换为响应
type Func func(w http.ResponseWriter, r *http.Request) (any, error)

// bizError 的内容会原样展示给用户，其他错误只写日志
type bizError string

func (e bizError) Error() string { return string(e) }

func fail(format string, args ...any) error { return bizError(fmt.Sprintf(format, args...)) }

func (f Func) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, err := f(w, r)
	var biz bizError
	switch {
	case err == nil:
		common.Success(w, data)
	case errors.As(err, &biz):
		common.Error(w, biz.Error())
	default:
		log.Printf("%s %s 失败: %v", r.Method, r.URL.Path, err)
		common.Error(w, "系统错误")
	}
}

const maxBody = 1 << 20

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		return fail("请求参数有误")
	}
	return nil
}

func pathID(r *http.Request) (types.ID, error) {
	id, err := types.ParseID(r.PathValue("id"))
	if err != nil {
		return 0, fail("无效的ID")
	}
	return id, nil
}

// queryIDs 解析 ids=1,2,3，兼容 ids=1&ids=2
func queryIDs(r *http.Request) ([]types.ID, error) {
	var ids []types.ID
	for _, s := range strings.Split(strings.Join(r.URL.Query()["ids"], ","), ",") {
		id, err := types.ParseID(s)
		if err != nil {
			return nil, fail("无效的ID")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// toStrings 用于查询 varchar 类型的 ID 列
func toStrings(ids []types.ID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func pathStatus(r *http.Request) (types.Int, error) {
	switch r.PathValue("status") {
	case "0":
		return model.StatusOff, nil
	case "1":
		return model.StatusOn, nil
	}
	return 0, fail("无效的状态")
}

const maxPageSize = 1000

// paginate 执行 COUNT 和当前页查询；q 需已带好筛选条件
func paginate[T any](r *http.Request, q *gorm.DB, order string) (*model.Page[T], error) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
	page = min(max(page, 1), 1_000_000)
	if size <= 0 {
		size = 10
	}
	size = min(size, maxPageSize)

	res := &model.Page[T]{Records: []T{}}
	q = q.Model(new(T)).Session(&gorm.Session{})
	if err := q.Count(&res.Total).Error; err != nil {
		return nil, err
	}
	res.Pages = (res.Total + int64(size) - 1) / int64(size)
	err := q.Order(order).Offset((page - 1) * size).Limit(size).Find(&res.Records).Error
	return res, err
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// whereLike 在 value 非空时追加模糊查询；column 只能是代码中的常量
func whereLike(q *gorm.DB, column, value string) *gorm.DB {
	if value = strings.TrimSpace(value); value == "" {
		return q
	}
	return q.Where(column+" LIKE ?", "%"+likeEscaper.Replace(value)+"%")
}

// dupName 把唯一索引冲突转换为用户可读的提示
func dupName(err error, msg string) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return bizError(msg)
	}
	return err
}

// notFound 把查不到记录转换为用户可读的提示
func notFound(err error, msg string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return bizError(msg)
	}
	return err
}

var phonePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)
