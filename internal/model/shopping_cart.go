package model

import "reggie_take_ut/pkg/types"

// ShoppingCart 购物车实体
type ShoppingCart struct {
	ID         types.ID    `json:"id"`         // ID
	Name       string      `json:"name"`       // 名称
	UserID     types.ID    `json:"userId"`     // 用户ID
	DishID     *types.ID   `json:"dishId"`     // 菜品ID，与 SetmealID 二选一
	SetmealID  *types.ID   `json:"setmealId"`  // 套餐ID
	DishFlavor string      `json:"dishFlavor"` // 口味
	Number     types.Int   `json:"number"`     // 数量
	Amount     types.Money `json:"amount"`     // 单价，单位元
	Image      string      `json:"image"`      // 图片
	CreateTime types.Time  `json:"createTime"` // 创建时间
}
