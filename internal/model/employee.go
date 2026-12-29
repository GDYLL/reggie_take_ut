package model

import "reggie_take_ut/pkg/types"

// Employee 员工实体
type Employee struct {
	ID       types.ID   `json:"id"`       // 员工ID
	Username string     `json:"username"` // 用户名
	Name     string     `json:"name"`     // 姓名
	Password string     `json:"-"`        // 密码摘要，不对外输出
	Phone    string     `json:"phone"`    // 手机号
	Sex      string     `json:"sex"`      // 性别
	IDNumber string     `json:"idNumber"` // 身份证号码
	Status   *types.Int `json:"status"`   // 状态，指针用于区分"未传"和 0（禁用）
	Audit
}
