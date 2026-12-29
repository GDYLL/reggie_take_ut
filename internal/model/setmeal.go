package model

import "reggie_take_ut/pkg/types"

// Setmeal 套餐实体
type Setmeal struct {
	ID          types.ID    `json:"id"`          // 套餐ID
	CategoryID  types.ID    `json:"categoryId"`  // 分类ID
	Name        string      `json:"name"`        // 套餐名称
	Price       types.Money `json:"price"`       // 套餐价格，单位分
	Status      types.Int   `json:"status"`      // 状态 0:停用 1:启用
	Code        string      `json:"code"`        // 编码
	Description string      `json:"description"` // 描述信息
	Image       string      `json:"image"`       // 图片
	Audit
}

// SetmealDish 套餐菜品关系实体。
// 表中 setmeal_id、dish_id 是 varchar，查询时必须传字符串：
// 与整数比较时 MySQL 会转成浮点数，相邻的雪花 ID 会被当成相等。
type SetmealDish struct {
	ID        types.ID    `json:"id"`        // ID
	SetmealID types.ID    `json:"setmealId"` // 套餐ID
	DishID    types.ID    `json:"dishId"`    // 菜品ID
	Name      string      `json:"name"`      // 菜品名称（冗余字段）
	Price     types.Money `json:"price"`     // 菜品原价，单位分（冗余字段）
	Copies    types.Int   `json:"copies"`    // 份数
	Sort      types.Int   `json:"sort"`      // 排序
	Audit
}

// SetmealDto 带菜品和分类名称的套餐
type SetmealDto struct {
	Setmeal
	SetmealDishes []SetmealDish `json:"setmealDishes"`
	CategoryName  string        `json:"categoryName"`
}
