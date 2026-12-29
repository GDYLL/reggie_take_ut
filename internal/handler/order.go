package handler

import (
	"errors"
	"net/http"
	"time"

	"gorm.io/gorm"

	"reggie_take_ut/internal/global"
	"reggie_take_ut/internal/model"
	"reggie_take_ut/pkg/common"
	"reggie_take_ut/pkg/idgen"
	"reggie_take_ut/pkg/types"
)

type OrderController struct{}

// Submit 用当前购物车下单。项目未接入支付，与 Java 版一致，下单后直接进入待派送。
func (OrderController) Submit(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		AddressBookID types.ID  `json:"addressBookId"`
		PayMethod     types.Int `json:"payMethod"`
		Remark        string    `json:"remark"`
	}
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	if len([]rune(in.Remark)) > 100 {
		return nil, fail("备注不能超过100个字")
	}
	if in.PayMethod != 2 {
		in.PayMethod = 1
	}
	uid := common.CurrentID(r.Context())
	err := global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, uid); err != nil { // 防止重复点击生成两个订单
			return err
		}
		cart, err := cartOf(tx, uid)
		if err != nil {
			return err
		}
		if len(cart) == 0 {
			return fail("购物车为空，不能下单")
		}
		var user model.User
		if err := tx.First(&user, uid).Error; err != nil {
			return err
		}
		var addr model.AddressBook
		if err := tx.Where("user_id = ?", uid).First(&addr, in.AddressBookID).Error; err != nil {
			return notFound(err, "用户地址信息有误，不能下单")
		}
		if err := checkOnSale(tx, cart); err != nil {
			return err
		}

		orderID := types.ID(idgen.Next())
		var total types.Money
		details := make([]model.OrderDetail, len(cart))
		for i, c := range cart {
			total += c.Amount * types.Money(c.Number)
			details[i] = model.OrderDetail{
				ID: types.ID(idgen.Next()), OrderID: orderID, Name: c.Name, Image: c.Image,
				DishID: c.DishID, SetmealID: c.SetmealID, DishFlavor: c.DishFlavor,
				Number: c.Number, Amount: c.Amount,
			}
		}
		userName := user.Name
		if userName == "" { // 手机号注册的用户没有姓名
			userName = addr.Consignee
		}
		now := types.Now()
		order := model.Orders{
			ID: orderID, Number: orderID.String(), Status: model.OrderToDeliver, UserID: uid,
			AddressBookID: addr.ID, OrderTime: now, CheckoutTime: now, PayMethod: in.PayMethod,
			Amount: total, Remark: in.Remark, UserName: userName, Phone: addr.Phone,
			Address: addr.ProvinceName + addr.CityName + addr.DistrictName + addr.Detail, Consignee: addr.Consignee,
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		if err := tx.Create(&details).Error; err != nil {
			return err
		}
		return cleanCart(tx, uid)
	})
	return "下单成功", err
}

// checkOnSale 确认购物车中的商品仍在售
func checkOnSale(tx *gorm.DB, cart []model.ShoppingCart) error {
	for _, c := range cart {
		q := tx.Where("status = ?", model.StatusOn)
		if c.DishID != nil {
			q = q.Model(&model.Dish{}).Where("id = ?", *c.DishID)
		} else {
			q = q.Model(&model.Setmeal{}).Where("id = ?", c.SetmealID)
		}
		var n int64
		if err := q.Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return fail("%s已停售，请从购物车移除", c.Name)
		}
	}
	return nil
}

// Page 管理端订单列表，可按订单号和下单时间筛选
func (OrderController) Page(_ http.ResponseWriter, r *http.Request) (any, error) {
	query := r.URL.Query()
	q := whereLike(global.DB.WithContext(r.Context()), "number", query.Get("number"))
	for _, c := range []struct{ param, cond string }{
		{"beginTime", "order_time >= ?"},
		{"endTime", "order_time <= ?"},
	} {
		s := query.Get(c.param)
		if s == "" {
			continue
		}
		t, err := time.ParseInLocation(time.DateTime, s, time.Local)
		if err != nil {
			return nil, fail("时间格式有误")
		}
		q = q.Where(c.cond, t)
	}
	return paginate[model.Orders](r, q, "order_time DESC, id DESC")
}

// UserPage 当前用户的订单（含明细）
func (OrderController) UserPage(_ http.ResponseWriter, r *http.Request) (any, error) {
	db := global.DB.WithContext(r.Context())
	page, err := paginate[model.Orders](r, db.Where("user_id = ?", common.CurrentID(r.Context())), "order_time DESC, id DESC")
	if err != nil {
		return nil, err
	}
	dtos, err := orderDtos(db, page.Records)
	return model.Page[model.OrdersDto]{Records: dtos, Total: page.Total, Pages: page.Pages}, err
}

func (OrderController) List(_ http.ResponseWriter, r *http.Request) (any, error) {
	db := global.DB.WithContext(r.Context())
	var orders []model.Orders
	err := db.Where("user_id = ?", common.CurrentID(r.Context())).Order("order_time DESC, id DESC").Find(&orders).Error
	if err != nil {
		return nil, err
	}
	return orderDtos(db, orders)
}

// Details 管理端查看订单明细
func (OrderController) Details(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	list := []model.OrderDetail{}
	return list, global.DB.WithContext(r.Context()).Where("order_id = ?", id).Order("id").Find(&list).Error
}

// previousStatus 给出变更到目标状态前，订单必须处于的状态
var previousStatus = map[types.Int]types.Int{
	model.OrderDelivered: model.OrderToDeliver,
	model.OrderCompleted: model.OrderDelivered,
	model.OrderCancelled: model.OrderToDeliver,
}

// UpdateStatus 派送、完成或取消订单
func (OrderController) UpdateStatus(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		ID     types.ID
		Status types.Int
	}
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	from, ok := previousStatus[in.Status]
	if !ok {
		return nil, fail("无效的订单状态")
	}
	res := global.DB.WithContext(r.Context()).Model(&model.Orders{}).
		Where("id = ? AND status = ?", in.ID, from).Update("status", in.Status)
	if res.Error == nil && res.RowsAffected == 0 {
		return nil, fail("订单不存在或状态已变更，请刷新后重试")
	}
	return "订单状态修改成功", res.Error
}

// Again 再来一单：用历史订单重置购物车，价格取当前值，跳过已停售的商品
func (OrderController) Again(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ ID types.ID }
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	uid := common.CurrentID(r.Context())
	err := global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, uid); err != nil {
			return err
		}
		var order model.Orders
		if err := tx.Where("user_id = ?", uid).First(&order, in.ID).Error; err != nil {
			return notFound(err, "订单不存在")
		}
		var details []model.OrderDetail
		if err := tx.Where("order_id = ?", order.ID).Order("id").Find(&details).Error; err != nil {
			return err
		}
		var rows []*model.ShoppingCart
		for _, d := range details {
			it := cartItem{DishFlavor: d.DishFlavor}
			if d.DishID != nil {
				it.DishID = *d.DishID
			} else if d.SetmealID != nil {
				it.SetmealID = *d.SetmealID
			}
			row, err := it.newRow(tx, uid, d.Number)
			var biz bizError
			if errors.As(err, &biz) {
				continue
			}
			if err != nil {
				return err
			}
			rows = append(rows, row)
		}
		if len(rows) == 0 {
			return fail("订单中的商品均已停售")
		}
		if err := cleanCart(tx, uid); err != nil {
			return err
		}
		return tx.Create(&rows).Error
	})
	return "操作成功", err
}

func orderDtos(tx *gorm.DB, orders []model.Orders) ([]model.OrdersDto, error) {
	dtos := make([]model.OrdersDto, len(orders))
	if len(orders) == 0 {
		return dtos, nil
	}
	ids := make([]types.ID, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
	}
	var details []model.OrderDetail
	if err := tx.Where("order_id IN ?", ids).Order("id").Find(&details).Error; err != nil {
		return nil, err
	}
	byOrder := map[types.ID][]model.OrderDetail{}
	for _, d := range details {
		byOrder[d.OrderID] = append(byOrder[d.OrderID], d)
	}
	for i, o := range orders {
		dtos[i] = model.OrdersDto{Orders: o, OrderDetails: byOrder[o.ID]}
		if dtos[i].OrderDetails == nil {
			dtos[i].OrderDetails = []model.OrderDetail{}
		}
	}
	return dtos, nil
}
