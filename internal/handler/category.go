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

type CategoryController struct{}

const dupCategory = "该分类名称已存在"

func (CategoryController) Page(_ http.ResponseWriter, r *http.Request) (any, error) {
	return paginate[model.Category](r, global.DB.WithContext(r.Context()), "sort, id")
}

// List 按类型查询分类，不传 type 时返回全部
func (CategoryController) List(_ http.ResponseWriter, r *http.Request) (any, error) {
	q := global.DB.WithContext(r.Context())
	if t := r.URL.Query().Get("type"); t != "" {
		q = q.Where("type = ?", t)
	}
	list := []model.Category{}
	return list, q.Order("sort, update_time DESC").Find(&list).Error
}

func (CategoryController) Get(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	var c model.Category
	err = global.DB.WithContext(r.Context()).First(&c, id).Error
	return c, notFound(err, "分类不存在")
}

func (CategoryController) Save(w http.ResponseWriter, r *http.Request) (any, error) {
	var c model.Category
	if err := decode(w, r, &c); err != nil {
		return nil, err
	}
	if c.Name = strings.TrimSpace(c.Name); c.Name == "" {
		return nil, fail("分类名称不能为空")
	}
	if c.Type != model.CategoryDish && c.Type != model.CategorySetmeal {
		return nil, fail("无效的分类类型")
	}
	c.ID = types.ID(idgen.Next())
	c.Audit = model.NewAudit(common.CurrentID(r.Context()))
	if err := global.DB.WithContext(r.Context()).Create(&c).Error; err != nil {
		return nil, dupName(err, dupCategory)
	}
	return "新增分类成功", nil
}

func (CategoryController) Update(w http.ResponseWriter, r *http.Request) (any, error) {
	var c model.Category
	if err := decode(w, r, &c); err != nil {
		return nil, err
	}
	if c.Name = strings.TrimSpace(c.Name); c.Name == "" {
		return nil, fail("分类名称不能为空")
	}
	c.Audit = model.NewAudit(common.CurrentID(r.Context()))
	res := global.DB.WithContext(r.Context()).Model(&model.Category{}).Where("id = ?", c.ID).
		Select("name", "sort", "update_time", "update_user").Updates(&c)
	if res.Error != nil {
		return nil, dupName(res.Error, dupCategory)
	}
	if res.RowsAffected == 0 {
		return nil, fail("分类不存在")
	}
	return "修改分类成功", menuChanged(r.Context(), nil)
}

// Delete 删除分类；仍关联菜品或套餐时拒绝
func (CategoryController) Delete(_ http.ResponseWriter, r *http.Request) (any, error) {
	ids, err := queryIDs(r)
	if err != nil {
		return nil, err
	}
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&model.Dish{}).Where("category_id IN ?", ids).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return fail("当前分类下关联了菜品，不能删除")
		}
		if err := tx.Model(&model.Setmeal{}).Where("category_id IN ?", ids).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return fail("当前分类下关联了套餐，不能删除")
		}
		return tx.Where("id IN ?", ids).Delete(&model.Category{}).Error
	})
	return "删除分类成功", err
}

// checkCategory 确认分类存在且类型匹配
func checkCategory(tx *gorm.DB, id types.ID, typ types.Int) error {
	var n int64
	if err := tx.Model(&model.Category{}).Where("id = ? AND type = ?", id, typ).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return fail("请选择正确的分类")
	}
	return nil
}

// categoryNames 批量查询分类名称
func categoryNames(tx *gorm.DB, ids []types.ID) (map[types.ID]string, error) {
	names := map[types.ID]string{}
	if len(ids) == 0 {
		return names, nil
	}
	var list []model.Category
	if err := tx.Select("id", "name").Where("id IN ?", ids).Find(&list).Error; err != nil {
		return nil, err
	}
	for _, c := range list {
		names[c.ID] = c.Name
	}
	return names, nil
}
