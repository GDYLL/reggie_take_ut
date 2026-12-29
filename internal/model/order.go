package model

import "reggie_take_ut/pkg/types"

const (
	OrderPending   = 1 // 待付款
	OrderToDeliver = 2 // 待派送
	OrderDelivered = 3 // 已派送
	OrderCompleted = 4 // 已完成
	OrderCancelled = 5 // 已取消
)

// Orders 订单实体
type Orders struct {
	ID            types.ID    `json:"id"`            // 订单ID
	Number        string      `json:"number"`        // 订单号
	Status        types.Int   `json:"status"`        // 订单状态，见上方常量
	UserID        types.ID    `json:"userId"`        // 下单用户ID
	AddressBookID types.ID    `json:"addressBookId"` // 地址ID
	OrderTime     types.Time  `json:"orderTime"`     // 下单时间
	CheckoutTime  types.Time  `json:"checkoutTime"`  // 结账时间
	PayMethod     types.Int   `json:"payMethod"`     // 支付方式 1微信，2支付宝
	Amount        types.Money `json:"amount"`        // 实收金额，单位元
	Remark        string      `json:"remark"`        // 备注
	UserName      string      `json:"userName"`      // 用户名
	Phone         string      `json:"phone"`         // 手机号
	Address       string      `json:"address"`       // 地址
	Consignee     string      `json:"consignee"`     // 收货人
}

// OrderDetail 订单明细实体
type OrderDetail struct {
	ID         types.ID    `json:"id"`         // 订单明细ID
	Name       string      `json:"name"`       // 名称
	OrderID    types.ID    `json:"orderId"`    // 订单ID
	DishID     *types.ID   `json:"dishId"`     // 菜品ID
	SetmealID  *types.ID   `json:"setmealId"`  // 套餐ID
	DishFlavor string      `json:"dishFlavor"` // 口味
	Number     types.Int   `json:"number"`     // 数量
	Amount     types.Money `json:"amount"`     // 单价，单位元
	Image      string      `json:"image"`      // 图片
}

// OrdersDto 带明细的订单
type OrdersDto struct {
	Orders
	OrderDetails []OrderDetail `json:"orderDetails"`
}
