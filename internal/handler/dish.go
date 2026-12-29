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

type DishController struct{}

const dupDish = "该菜品名称已存在"

func (DishController) Page(_ http.ResponseWriter, r *http.Request) (any, error) {
	db := global.DB.WithContext(r.Context())
	page, err := paginate[model.Dish](r, whereLike(db, "name", r.URL.Query().Get("name")), "update_time DESC, id DESC")
	if err != nil {
		return nil, err
	}
	dtos, err := dishDtos(db, page.Records, false)
	return model.Page[model.DishDto]{Records: dtos, Total: page.Total, Pages: page.Pages}, err
}

// List 返回在售菜品（含口味），供移动端点餐和管理端套餐选菜使用
func (DishController) List(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := queryCategoryID(r)
	if err != nil {
		return nil, err
	}
	name := r.URL.Query().Get("name")
	load := func() ([]model.DishDto, error) {
		db := global.DB.WithContext(r.Context())
		q := whereLike(db, "name", name).Where("status = ?", model.StatusOn)
		if id > 0 {
			q = q.Where("category_id = ?", id)
		}
		var list []model.Dish
		if err := q.Order("sort, update_time DESC").Find(&list).Error; err != nil {
			return nil, err
		}
		return dishDtos(db, list, true)
	}
	if name != "" { // 搜索词变化多，不缓存
		return load()
	}
	return cachedMenu(r.Context(), "dish:"+id.String(), load)
}

func (DishController) Get(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, err
	}
	db := global.DB.WithContext(r.Context())
	var dish model.Dish
	if err := db.First(&dish, id).Error; err != nil {
		return nil, notFound(err, "菜品不存在")
	}
	dtos, err := dishDtos(db, []model.Dish{dish}, true)
	if err != nil {
		return nil, err
	}
	return dtos[0], nil
}

func (DishController) Save(w http.ResponseWriter, r *http.Request) (any, error) {
	dto, err := decodeDish(w, r)
	if err != nil {
		return nil, err
	}
	dto.ID = types.ID(idgen.Next())
	dto.Audit = model.NewAudit(common.CurrentID(r.Context()))
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := checkCategory(tx, dto.CategoryID, model.CategoryDish); err != nil {
			return err
		}
		if err := tx.Create(&dto.Dish).Error; err != nil {
			return dupName(err, dupDish)
		}
		return replaceFlavors(tx, dto)
	})
	return "新增菜品成功", menuChanged(r.Context(), err)
}

// Update 修改菜品和口味。编辑页没有售卖状态控件却固定提交 status=1，
// 因此这里不更新状态，以免编辑停售菜品时被意外起售。
func (DishController) Update(w http.ResponseWriter, r *http.Request) (any, error) {
	dto, err := decodeDish(w, r)
	if err != nil {
		return nil, err
	}
	dto.Audit = model.NewAudit(common.CurrentID(r.Context()))
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := checkCategory(tx, dto.CategoryID, model.CategoryDish); err != nil {
			return err
		}
		res := tx.Model(&model.Dish{}).Where("id = ?", dto.ID).
			Select("name", "category_id", "price", "code", "image", "description", "update_time", "update_user").
			Updates(&dto.Dish)
		if res.Error != nil {
			return dupName(res.Error, dupDish)
		}
		if res.RowsAffected == 0 {
			return fail("菜品不存在")
		}
		return replaceFlavors(tx, dto)
	})
	return "修改菜品成功", menuChanged(r.Context(), err)
}

func (DishController) UpdateStatus(_ http.ResponseWriter, r *http.Request) (any, error) {
	return updateStatus(r, &model.Dish{})
}

// Delete 批量删除菜品；任何一个在售或被套餐引用时全部不删
func (DishController) Delete(_ http.ResponseWriter, r *http.Request) (any, error) {
	ids, err := queryIDs(r)
	if err != nil {
		return nil, err
	}
	err = global.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&model.Dish{}).Where("id IN ? AND status = ?", ids, model.StatusOn).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return fail("菜品正在售卖中，不能删除")
		}
		if err := tx.Model(&model.SetmealDish{}).Where("dish_id IN ?", toStrings(ids)).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return fail("菜品已被套餐关联，不能删除")
		}
		if err := tx.Where("dish_id IN ?", ids).Delete(&model.DishFlavor{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", ids).Delete(&model.Dish{}).Error
	})
	return "删除菜品成功", menuChanged(r.Context(), err)
}

// queryCategoryID 解析可选的 categoryId，未传时返回 0
func queryCategoryID(r *http.Request) (types.ID, error) {
	s := r.URL.Query().Get("categoryId")
	if s == "" {
		return 0, nil
	}
	id, err := types.ParseID(s)
	if err != nil {
		return 0, fail("无效的分类")
	}
	return id, nil
}

func decodeDish(w http.ResponseWriter, r *http.Request) (*model.DishDto, error) {
	var dto model.DishDto
	if err := decode(w, r, &dto); err != nil {
		return nil, err
	}
	if dto.Name = strings.TrimSpace(dto.Name); dto.Name == "" {
		return nil, fail("菜品名称不能为空")
	}
	if dto.Price <= 0 {
		return nil, fail("菜品价格必须大于0")
	}
	return &dto, nil
}

// replaceFlavors 先删后插，保存菜品的全部口味
func replaceFlavors(tx *gorm.DB, dto *model.DishDto) error {
	if err := tx.Where("dish_id = ?", dto.ID).Delete(&model.DishFlavor{}).Error; err != nil {
		return err
	}
	var flavors []model.DishFlavor
	for _, f := range dto.Flavors {
		if f.Name == "" { // 页面上添加了口味行但没有填写
			continue
		}
		f.ID, f.DishID, f.Audit = types.ID(idgen.Next()), dto.ID, dto.Audit
		flavors = append(flavors, f)
	}
	if len(flavors) == 0 {
		return nil
	}
	return tx.Create(&flavors).Error
}

func dishDtos(tx *gorm.DB, dishes []model.Dish, withFlavors bool) ([]model.DishDto, error) {
	ids := make([]types.ID, len(dishes))
	categoryIDs := make([]types.ID, len(dishes))
	for i, d := range dishes {
		ids[i], categoryIDs[i] = d.ID, d.CategoryID
	}
	names, err := categoryNames(tx, categoryIDs)
	if err != nil {
		return nil, err
	}
	flavors := map[types.ID][]model.DishFlavor{}
	if withFlavors && len(ids) > 0 {
		var list []model.DishFlavor
		if err := tx.Where("dish_id IN ?", ids).Order("id").Find(&list).Error; err != nil {
			return nil, err
		}
		for _, f := range list {
			flavors[f.DishID] = append(flavors[f.DishID], f)
		}
	}
	dtos := make([]model.DishDto, len(dishes))
	for i, d := range dishes {
		dtos[i] = model.DishDto{Dish: d, CategoryName: names[d.CategoryID], Flavors: flavors[d.ID]}
		if dtos[i].Flavors == nil {
			dtos[i].Flavors = []model.DishFlavor{}
		}
	}
	return dtos, nil
}

// updateStatus 批量起售/停售，用于菜品和套餐
func updateStatus(r *http.Request, table any) (any, error) {
	status, err := pathStatus(r)
	if err != nil {
		return nil, err
	}
	ids, err := queryIDs(r)
	if err != nil {
		return nil, err
	}
	err = global.DB.WithContext(r.Context()).Model(table).Where("id IN ?", ids).Updates(map[string]any{
		"status":      status,
		"update_time": types.Now(),
		"update_user": common.CurrentID(r.Context()),
	}).Error
	return "状态修改成功", menuChanged(r.Context(), err)
}
