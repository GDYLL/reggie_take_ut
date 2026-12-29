package model

import "reggie_take_ut/pkg/types"

const (
	StatusOff = 0 // 停售 / 禁用
	StatusOn  = 1 // 起售 / 正常
)

// Dish 菜品实体
type Dish struct {
	ID          types.ID    `json:"id"`          // 菜品ID
	Name        string      `json:"name"`        // 菜品名称
	CategoryID  types.ID    `json:"categoryId"`  // 菜品分类ID
	Price       types.Money `json:"price"`       // 菜品价格，单位分
	Code        string      `json:"code"`        // 商品码
	Image       string      `json:"image"`       // 图片
	Description string      `json:"description"` // 描述信息
	Status      types.Int   `json:"status"`      // 0 停售 1 起售
	Sort        types.Int   `json:"sort"`        // 顺序
	Audit
}

// DishFlavor 菜品口味实体
type DishFlavor struct {
	ID     types.ID `json:"id"`     // 菜品口味ID
	DishID types.ID `json:"dishId"` // 菜品ID
	Name   string   `json:"name"`   // 口味名称
	Value  string   `json:"value"`  // 口味数据列表，JSON 数组字符串
	Audit
}

// DishDto 带口味和分类名称的菜品
type DishDto struct {
	Dish
	// 移动端用 Array.isArray(flavors) 区分菜品和套餐，没有口味时也必须输出 []
	Flavors      []DishFlavor `json:"flavors"`
	CategoryName string       `json:"categoryName"`
}

// SetmealDishDetail 套餐详情中的菜品
type SetmealDishDetail struct {
	Dish
	Copies types.Int `json:"copies"` // 份数
}
