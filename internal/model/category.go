package model

import "reggie_take_ut/pkg/types"

const (
	CategoryDish    = 1 // 菜品分类
	CategorySetmeal = 2 // 套餐分类
)

// Category 分类实体
type Category struct {
	ID   types.ID  `json:"id"`   // 分类ID
	Type types.Int `json:"type"` // 类型 1 菜品分类 2 套餐分类
	Name string    `json:"name"` // 分类名称
	Sort types.Int `json:"sort"` // 顺序
	Audit
}
