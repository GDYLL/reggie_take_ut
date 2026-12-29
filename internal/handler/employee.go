package handler

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"gorm.io/gorm"

	"reggie_take_ut/internal/global"
	"reggie_take_ut/internal/model"
	"reggie_take_ut/pkg/common"
	"reggie_take_ut/pkg/idgen"
	"reggie_take_ut/pkg/session"
	"reggie_take_ut/pkg/types"
)

type EmployeeController struct{}

const (
	defaultPassword = "123456"
	dupUsername     = "用户名已存在"
)

// md5Hex 与 Java 版及种子数据的密码格式保持一致
func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (EmployeeController) Login(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ Username, Password string }
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	var emp model.Employee
	err := global.DB.WithContext(r.Context()).Where("username = ?", in.Username).First(&emp).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if err != nil || subtle.ConstantTimeCompare([]byte(emp.Password), []byte(md5Hex(in.Password))) != 1 {
		return nil, fail("用户名或密码错误")
	}
	if emp.Status == nil || *emp.Status != model.StatusOn {
		return nil, fail("账号已禁用")
	}
	return emp, session.Login(w, r, session.Employee, emp.ID)
}

func (EmployeeController) Logout(w http.ResponseWriter, r *http.Request) (any, error) {
	return "退出成功", session.Logout(w, r, session.Employee)
}

func (EmployeeController) Save(w http.ResponseWriter, r *http.Request) (any, error) {
	var emp model.Employee
	if err := decode(w, r, &emp); err != nil {
		return nil, err
	}
	if emp.Username = strings.TrimSpace(emp.Username); emp.Username == "" {
		return nil, fail("用户名不能为空")
	}
	status := types.Int(model.StatusOn)
	emp.ID = types.ID(idgen.Next())
	emp.Password = md5Hex(defaultPassword)
	emp.Status = &status
	emp.Audit = model.NewAudit(common.CurrentID(r.Context()))
	if err := global.DB.WithContext(r.Context()).Create(&emp).Error; err != nil {
		return nil, dupName(err, dupUsername)
	}
	return "新增员工成功", nil
}

func (EmployeeController) Page(_ http.ResponseWriter, r *http.Request) (any, error) {
	q := whereLike(global.DB.WithContext(r.Context()), "name", r.URL.Query().Get("name"))
	return paginate[model.Employee](r, q, "update_time DESC, id DESC")
}

func (EmployeeController) Get(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var emp model.Employee
	err = global.DB.WithContext(r.Context()).First(&emp, id).Error
	return emp, notFound(err, "未找到该员工")
}

// Update 修改员工信息，也用于启用/禁用（此时只传 id 和 status），因此只更新非零值字段
func (EmployeeController) Update(w http.ResponseWriter, r *http.Request) (any, error) {
	var in model.Employee
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	me := common.CurrentID(r.Context())
	if in.Status != nil {
		if *in.Status != model.StatusOn && *in.Status != model.StatusOff {
			return nil, fail("无效的状态")
		}
		if in.ID == me && *in.Status == model.StatusOff {
			return nil, fail("不能禁用当前登录的账号")
		}
	}
	res := global.DB.WithContext(r.Context()).Model(&model.Employee{}).Where("id = ?", in.ID).Updates(&model.Employee{
		Username: strings.TrimSpace(in.Username),
		Name:     in.Name,
		Phone:    in.Phone,
		Sex:      in.Sex,
		IDNumber: in.IDNumber,
		Status:   in.Status,
		Audit:    model.Audit{UpdateTime: types.Now(), UpdateUser: me},
	})
	if res.Error != nil {
		return nil, dupName(res.Error, dupUsername)
	}
	if res.RowsAffected == 0 {
		return nil, fail("未找到该员工")
	}
	return "员工信息修改成功", nil
}
