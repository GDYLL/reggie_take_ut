package handler

import (
	"errors"
	"net/http"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"reggie_take_ut/internal/global"
	"reggie_take_ut/internal/model"
	"reggie_take_ut/pkg/common"
	"reggie_take_ut/pkg/idgen"
	"reggie_take_ut/pkg/types"
)

type ShoppingCartController struct{}

// cartItem 是前端传入的商品标识。请求里的名称和金额不可信，一律以数据库为准。
type cartItem struct {
	DishID     types.ID `json:"dishId"`
	SetmealID  types.ID `json:"setmealId"`
	DishFlavor string   `json:"dishFlavor"`
}

func decodeCartItem(w http.ResponseWriter, r *http.Request) (it cartItem, err error) {
	if err = decode(w, r, &it); err == nil && (it.DishID > 0) == (it.SetmealID > 0) {
		err = fail("请选择菜品或套餐")
	}
	return it, err
}

// lockUser 锁定用户行，使同一用户的购物车、下单、默认地址操作串行执行
func lockUser(tx *gorm.DB, uid types.ID) error {
	var u model.User
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&u, uid).Error
	return notFound(err, common.NotLogin)
}

// find 查找购物车中的同款商品。未指定口味时取最近加入的一条，
// 因为菜单页的加减按钮只传菜品 ID。
func (it cartItem) find(tx *gorm.DB, uid types.ID) (*model.ShoppingCart, error) {
	q := tx.Where("user_id = ?", uid)
	if it.DishID > 0 {
		q = q.Where("dish_id = ?", it.DishID)
		if it.DishFlavor != "" {
			q = q.Where("dish_flavor = ?", it.DishFlavor)
		}
	} else {
		q = q.Where("setmeal_id = ?", it.SetmealID)
	}
	var row model.ShoppingCart
	err := q.Order("id DESC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &row, err
}

// newRow 按数据库中的在售商品构造购物车记录
func (it cartItem) newRow(tx *gorm.DB, uid types.ID, number types.Int) (*model.ShoppingCart, error) {
	row := &model.ShoppingCart{
		ID: types.ID(idgen.Next()), UserID: uid, DishFlavor: it.DishFlavor, Number: number, CreateTime: types.Now(),
	}
	if it.DishID > 0 {
		var d model.Dish
		if err := tx.Where("status = ?", model.StatusOn).First(&d, it.DishID).Error; err != nil {
			return nil, notFound(err, "该菜品已停售")
		}
		row.DishID, row.Name, row.Image, row.Amount = &d.ID, d.Name, d.Image, d.Price.CentsToYuan()
		return row, nil
	}
	var s model.Setmeal
	if err := tx.Where("status = ?", model.StatusOn).First(&s, it.SetmealID).Error; err != nil {
		return nil, notFound(err, "该套餐已停售")
	}
	row.SetmealID, row.Name, row.Image, row.Amount = &s.ID, s.Name, s.Image, s.Price.CentsToYuan()
	return row, nil
}

func (ShoppingCartController) Add(w http.ResponseWriter, r *http.Request) (any, error) {
	it, err := decodeCartItem(w, r)
	if err != nil {
		return nil, err
	}
	uid := common.CurrentID(r.Context())
	var row *model.ShoppingCart
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) (err error) {
		if err = lockUser(tx, uid); err != nil {
			return err
		}
		if row, err = it.find(tx, uid); err != nil {
			return err
		}
		if row != nil {
			row.Number++
			return tx.Model(row).Update("number", row.Number).Error
		}
		if row, err = it.newRow(tx, uid, 1); err != nil {
			return err
		}
		return tx.Create(row).Error
	})
	return row, err
}

// Sub 数量减一，减到 0 时移除；返回的 number 为 0 时前端会隐藏数量
func (ShoppingCartController) Sub(w http.ResponseWriter, r *http.Request) (any, error) {
	it, err := decodeCartItem(w, r)
	if err != nil {
		return nil, err
	}
	uid := common.CurrentID(r.Context())
	var row *model.ShoppingCart
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) (err error) {
		if err = lockUser(tx, uid); err != nil {
			return err
		}
		if row, err = it.find(tx, uid); err != nil {
			return err
		}
		if row == nil {
			return fail("购物车中没有该商品")
		}
		row.Number--
		if row.Number <= 0 {
			return tx.Delete(row).Error
		}
		return tx.Model(row).Update("number", row.Number).Error
	})
	return row, err
}

func (ShoppingCartController) List(_ http.ResponseWriter, r *http.Request) (any, error) {
	return cartOf(global.DB.WithContext(r.Context()), common.CurrentID(r.Context()))
}

func (ShoppingCartController) Clean(_ http.ResponseWriter, r *http.Request) (any, error) {
	return "清空购物车成功", cleanCart(global.DB.WithContext(r.Context()), common.CurrentID(r.Context()))
}

func cartOf(tx *gorm.DB, uid types.ID) ([]model.ShoppingCart, error) {
	list := []model.ShoppingCart{}
	return list, tx.Where("user_id = ?", uid).Order("id").Find(&list).Error
}

func cleanCart(tx *gorm.DB, uid types.ID) error {
	return tx.Where("user_id = ?", uid).Delete(&model.ShoppingCart{}).Error
}
