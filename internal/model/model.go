package model

import "reggie_take_ut/pkg/types"

// Audit 是各业务表共有的审计字段
type Audit struct {
	CreateTime types.Time `json:"createTime"` // 创建时间
	UpdateTime types.Time `json:"updateTime"` // 更新时间
	CreateUser types.ID   `json:"createUser"` // 创建人
	UpdateUser types.ID   `json:"updateUser"` // 修改人
}

func NewAudit(by types.ID) Audit {
	now := types.Now()
	return Audit{CreateTime: now, UpdateTime: now, CreateUser: by, UpdateUser: by}
}

// Page 分页结果
type Page[T any] struct {
	Records []T   `json:"records"`
	Total   int64 `json:"total"`
	Pages   int64 `json:"pages"` // 总页数，移动端据此判断是否加载完
}
