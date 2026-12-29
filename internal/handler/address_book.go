package handler

import (
	"net/http"
	"strings"

	"gorm.io/gorm"

	"reggie_take_ut/internal/global"
	"reggie_take_ut/internal/model"
	"reggie_take_ut/pkg/common"
	"reggie_take_ut/pkg/idgen"
	"reggie_take_ut/pkg/types"
)

// AddressBookController 的所有操作都限定在当前用户自己的地址内
type AddressBookController struct{}

const noAddress = "没有找到该地址"

func myAddresses(r *http.Request) *gorm.DB {
	return global.DB.WithContext(r.Context()).Where("user_id = ?", common.CurrentID(r.Context()))
}

func (AddressBookController) List(_ http.ResponseWriter, r *http.Request) (any, error) {
	list := []model.AddressBook{}
	return list, myAddresses(r).Order("is_default DESC, update_time DESC").Find(&list).Error
}

func (AddressBookController) Get(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var a model.AddressBook
	return a, notFound(myAddresses(r).First(&a, id).Error, noAddress)
}

func (AddressBookController) GetDefault(_ http.ResponseWriter, r *http.Request) (any, error) {
	var a model.AddressBook
	return a, notFound(myAddresses(r).Where("is_default = 1").First(&a).Error, noAddress)
}

func (AddressBookController) LastUpdate(_ http.ResponseWriter, r *http.Request) (any, error) {
	var a model.AddressBook
	return a, notFound(myAddresses(r).Order("update_time DESC").First(&a).Error, noAddress)
}

func (AddressBookController) Save(w http.ResponseWriter, r *http.Request) (any, error) {
	a, err := decodeAddress(w, r)
	if err != nil {
		return nil, err
	}
	uid := common.CurrentID(r.Context())
	a.ID = types.ID(idgen.Next())
	a.UserID = uid
	a.IsDefault = 0
	a.Audit = model.NewAudit(uid)
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, uid); err != nil {
			return err
		}
		// 第一个地址自动设为默认，否则结算页会因没有默认地址而一直跳回新增页
		var n int64
		if err := tx.Model(a).Where("user_id = ? AND is_default = 1", uid).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			a.IsDefault = 1
		}
		return tx.Create(a).Error
	})
	return a, err
}

func (AddressBookController) Update(w http.ResponseWriter, r *http.Request) (any, error) {
	a, err := decodeAddress(w, r)
	if err != nil {
		return nil, err
	}
	a.Audit = model.NewAudit(common.CurrentID(r.Context()))
	res := myAddresses(r).Model(&model.AddressBook{}).Where("id = ?", a.ID).
		Select("consignee", "phone", "sex", "province_code", "province_name", "city_code", "city_name",
			"district_code", "district_name", "detail", "label", "update_time", "update_user").Updates(a)
	if res.Error == nil && res.RowsAffected == 0 {
		return nil, fail(noAddress)
	}
	return "修改地址成功", res.Error
}

func (AddressBookController) SetDefault(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ ID types.ID }
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	uid := common.CurrentID(r.Context())
	err := global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := lockUser(tx, uid); err != nil {
			return err
		}
		mine := tx.Model(&model.AddressBook{}).Where("user_id = ?", uid).Session(&gorm.Session{})
		if err := mine.Where("is_default = 1").Update("is_default", 0).Error; err != nil {
			return err
		}
		res := mine.Where("id = ?", in.ID).Update("is_default", 1)
		if res.Error == nil && res.RowsAffected == 0 {
			return fail(noAddress)
		}
		return res.Error
	})
	return "设置默认地址成功", err
}

func (AddressBookController) Delete(_ http.ResponseWriter, r *http.Request) (any, error) {
	ids, err := queryIDs(r)
	if err != nil {
		return nil, err
	}
	return "删除地址成功", myAddresses(r).Where("id IN ?", ids).Delete(&model.AddressBook{}).Error
}

func decodeAddress(w http.ResponseWriter, r *http.Request) (*model.AddressBook, error) {
	var a model.AddressBook
	if err := decode(w, r, &a); err != nil {
		return nil, err
	}
	if strings.TrimSpace(a.Consignee) == "" || strings.TrimSpace(a.Detail) == "" {
		return nil, fail("请填写联系人和收货地址")
	}
	if !phonePattern.MatchString(a.Phone) {
		return nil, fail("手机号码不合法")
	}
	if a.Sex != "0" && a.Sex != "1" {
		return nil, fail("请选择性别")
	}
	return &a, nil
}
