package router

import (
	"net/http"

	"reggie_take_ut/internal/handler"
	"reggie_take_ut/pkg/common"
	"reggie_take_ut/pkg/session"
)

// New 注册全部路由。每条路由都要声明允许访问的身份，避免移动端用户访问管理接口。
func New() http.Handler {
	mux := http.NewServeMux()

	public := func(pattern string, h handler.Func) { mux.Handle(pattern, h) }
	employee := func(pattern string, h handler.Func) {
		mux.Handle(pattern, common.RequireLogin(h, session.Employee))
	}
	user := func(pattern string, h handler.Func) {
		mux.Handle(pattern, common.RequireLogin(h, session.User))
	}
	// 管理端和移动端都会用到的只读接口
	shared := func(pattern string, h handler.Func) {
		mux.Handle(pattern, common.RequireLogin(h, session.Employee, session.User))
	}

	// 静态资源
	mux.Handle("GET /backend/", http.StripPrefix("/backend/", http.FileServer(http.Dir("./static/backend"))))
	mux.Handle("GET /front/", http.StripPrefix("/front/", http.FileServer(http.Dir("./static/front"))))
	mux.Handle("GET /{$}", http.RedirectHandler("/front/index.html", http.StatusFound))

	// 图片
	var file handler.CommonController
	mux.HandleFunc("GET /common/download", file.Download)
	employee("POST /common/upload", file.Upload)

	// 员工
	var emp handler.EmployeeController
	public("POST /employee/login", emp.Login)
	public("POST /employee/logout", emp.Logout)
	employee("GET /employee/page", emp.Page)
	employee("GET /employee/{id}", emp.Get)
	employee("POST /employee", emp.Save)
	employee("PUT /employee", emp.Update)

	// 分类
	var category handler.CategoryController
	shared("GET /category/list", category.List)
	employee("GET /category/page", category.Page)
	employee("GET /category/{id}", category.Get)
	employee("POST /category", category.Save)
	employee("PUT /category", category.Update)
	employee("DELETE /category", category.Delete)

	// 菜品
	var dish handler.DishController
	shared("GET /dish/list", dish.List)
	employee("GET /dish/page", dish.Page)
	employee("GET /dish/{id}", dish.Get)
	employee("POST /dish", dish.Save)
	employee("PUT /dish", dish.Update)
	employee("DELETE /dish", dish.Delete)
	employee("POST /dish/status/{status}", dish.UpdateStatus)

	// 套餐
	var setmeal handler.SetmealController
	shared("GET /setmeal/list", setmeal.List)
	shared("GET /setmeal/dish/{id}", setmeal.Dishes)
	employee("GET /setmeal/page", setmeal.Page)
	employee("GET /setmeal/{id}", setmeal.Get)
	employee("POST /setmeal", setmeal.Save)
	employee("PUT /setmeal", setmeal.Update)
	employee("DELETE /setmeal", setmeal.Delete)
	employee("POST /setmeal/status/{status}", setmeal.UpdateStatus)

	// 移动端用户
	var u handler.UserController
	public("POST /user/sendMsg", u.SendMsg)
	public("POST /user/login", u.Login)
	public("POST /user/loginout", u.Logout)

	// 地址簿
	var address handler.AddressBookController
	user("GET /addressBook/list", address.List)
	user("GET /addressBook/default", address.GetDefault)
	user("GET /addressBook/lastUpdate", address.LastUpdate)
	user("GET /addressBook/{id}", address.Get)
	user("POST /addressBook", address.Save)
	user("PUT /addressBook", address.Update)
	user("PUT /addressBook/default", address.SetDefault)
	user("DELETE /addressBook", address.Delete)

	// 购物车
	var cart handler.ShoppingCartController
	user("GET /shoppingCart/list", cart.List)
	user("POST /shoppingCart/add", cart.Add)
	user("POST /shoppingCart/sub", cart.Sub)
	user("DELETE /shoppingCart/clean", cart.Clean)

	// 订单
	var order handler.OrderController
	user("POST /order/submit", order.Submit)
	user("POST /order/again", order.Again)
	user("GET /order/list", order.List)
	user("GET /order/userPage", order.UserPage)
	employee("GET /order/page", order.Page)
	employee("PUT /order", order.UpdateStatus)
	employee("GET /orderDetail/{id}", order.Details)

	return common.AccessLog(common.Recover(mux))
}
