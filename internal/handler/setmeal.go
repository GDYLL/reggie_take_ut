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

type SetmealController struct{}

const dupSetmeal = "该套餐名称已存在"

func (SetmealController) Page(_ http.ResponseWriter, r *http.Request) (any, error) {
	db := global.DB.WithContext(r.Context())
	page, err := paginate[model.Setmeal](r, whereLike(db, "name", r.URL.Query().Get("name")), "update_time DESC, id DESC")
	if err != nil {
		return nil, err
	}
	ids := make([]types.ID, len(page.Records))
	for i, s := range page.Records {
		ids[i] = s.CategoryID
	}
	names, err := categoryNames(db, ids)
	if err != nil {
		return nil, err
	}
	dtos := make([]model.SetmealDto, len(page.Records))
	for i, s := range page.Records {
		dtos[i] = model.SetmealDto{Setmeal: s, CategoryName: names[s.CategoryID], SetmealDishes: []model.SetmealDish{}}
	}
	return model.Page[model.SetmealDto]{Records: dtos, Total: page.Total, Pages: page.Pages}, nil
}

// List 返回分类下在售的套餐
func (SetmealController) List(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := queryCategoryID(r)
	if err != nil {
		return nil, err
	}
	return cachedMenu(r.Context(), "setmeal:"+id.String(), func() ([]model.Setmeal, error) {
		q := global.DB.WithContext(r.Context()).Where("status = ?", model.StatusOn)
		if id > 0 {
			q = q.Where("category_id = ?", id)
		}
		list := []model.Setmeal{}
		err := q.Order("update_time DESC").Find(&list).Error
		return list, err
	})
}

func (SetmealController) Get(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	db := global.DB.WithContext(r.Context())
	dto := model.SetmealDto{SetmealDishes: []model.SetmealDish{}}
	if err := db.First(&dto.Setmeal, id).Error; err != nil {
		return nil, notFound(err, "套餐不存在")
	}
	return dto, db.Where("setmeal_id = ?", id.String()).Order("sort, id").Find(&dto.SetmealDishes).Error
}

// Dishes 返回套餐包含的菜品及份数，供移动端展示
func (SetmealController) Dishes(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	db := global.DB.WithContext(r.Context())
	var links []model.SetmealDish
	if err := db.Where("setmeal_id = ?", id.String()).Order("sort, id").Find(&links).Error; err != nil {
		return nil, err
	}
	out := []model.SetmealDishDetail{}
	if len(links) == 0 {
		return out, nil
	}
	ids := make([]types.ID, len(links))
	for i, l := range links {
		ids[i] = l.DishID
	}
	var dishes []model.Dish
	if err := db.Where("id IN ?", ids).Find(&dishes).Error; err != nil {
		return nil, err
	}
	byID := map[types.ID]model.Dish{}
	for _, d := range dishes {
		byID[d.ID] = d
	}
	for _, l := range links {
		d, ok := byID[l.DishID]
		if !ok { // 菜品已不存在时用冗余字段兜底
			d = model.Dish{ID: l.DishID, Name: l.Name, Price: l.Price}
		}
		out = append(out, model.SetmealDishDetail{Dish: d, Copies: l.Copies})
	}
	return out, nil
}

func (SetmealController) Save(w http.ResponseWriter, r *http.Request) (any, error) {
	dto, err := decodeSetmeal(w, r)
	if err != nil {
		return nil, err
	}
	dto.ID = types.ID(idgen.Next())
	dto.Audit = model.NewAudit(common.CurrentID(r.Context()))
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := checkCategory(tx, dto.CategoryID, model.CategorySetmeal); err != nil {
			return err
		}
		if err := tx.Create(&dto.Setmeal).Error; err != nil {
			return dupName(err, dupSetmeal)
		}
		return replaceSetmealDishes(tx, dto)
	})
	return "新增套餐成功", menuChanged(r.Context(), err)
}

// Update 修改套餐，不更新售卖状态，原因同 DishController.Update
func (SetmealController) Update(w http.ResponseWriter, r *http.Request) (any, error) {
	dto, err := decodeSetmeal(w, r)
	if err != nil {
		return nil, err
	}
	dto.Audit = model.NewAudit(common.CurrentID(r.Context()))
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := checkCategory(tx, dto.CategoryID, model.CategorySetmeal); err != nil {
			return err
		}
		res := tx.Model(&model.Setmeal{}).Where("id = ?", dto.ID).
			Select("name", "category_id", "price", "code", "image", "description", "update_time", "update_user").
			Updates(&dto.Setmeal)
		if res.Error != nil {
			return dupName(res.Error, dupSetmeal)
		}
		if res.RowsAffected == 0 {
			return fail("套餐不存在")
		}
		return replaceSetmealDishes(tx, dto)
	})
	return "修改套餐成功", menuChanged(r.Context(), err)
}

func (SetmealController) UpdateStatus(_ http.ResponseWriter, r *http.Request) (any, error) {
	return updateStatus(r, &model.Setmeal{})
}

// Delete 批量删除套餐；任何一个在售时全部不删
func (SetmealController) Delete(_ http.ResponseWriter, r *http.Request) (any, error) {
	ids, err := queryIDs(r)
	if err != nil {
		return nil, err
	}
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&model.Setmeal{}).Where("id IN ? AND status = ?", ids, model.StatusOn).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return fail("套餐正在售卖中，不能删除")
		}
		if err := tx.Where("setmeal_id IN ?", toStrings(ids)).Delete(&model.SetmealDish{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", ids).Delete(&model.Setmeal{}).Error
	})
	return "删除套餐成功", menuChanged(r.Context(), err)
}

func decodeSetmeal(w http.ResponseWriter, r *http.Request) (*model.SetmealDto, error) {
	var dto model.SetmealDto
	if err := decode(w, r, &dto); err != nil {
		return nil, err
	}
	if dto.Name = strings.TrimSpace(dto.Name); dto.Name == "" {
		return nil, fail("套餐名称不能为空")
	}
	if dto.Price <= 0 {
		return nil, fail("套餐价格必须大于0")
	}
	if len(dto.SetmealDishes) == 0 {
		return nil, fail("请选择菜品")
	}
	for _, d := range dto.SetmealDishes {
		if d.DishID <= 0 || d.Copies <= 0 {
			return nil, fail("套餐菜品有误")
		}
	}
	return &dto, nil
}

func replaceSetmealDishes(tx *gorm.DB, dto *model.SetmealDto) error {
	if err := tx.Where("setmeal_id = ?", dto.ID.String()).Delete(&model.SetmealDish{}).Error; err != nil {
		return err
	}
	for i := range dto.SetmealDishes {
		d := &dto.SetmealDishes[i]
		d.ID, d.SetmealID, d.Sort, d.Audit = types.ID(idgen.Next()), dto.ID, types.Int(i), dto.Audit
	}
	return tx.Create(&dto.SetmealDishes).Error
}
