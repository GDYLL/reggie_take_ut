package common

import (
	"context"
	"log"
	"net/http"
	"runtime/debug"
	"time"

	"reggie_take_ut/pkg/session"
	"reggie_take_ut/pkg/types"
)

type ctxKey struct{}

// CurrentID 返回 RequireLogin 放行的登录者 ID
func CurrentID(ctx context.Context) types.ID {
	id, _ := ctx.Value(ctxKey{}).(types.ID)
	return id
}

// RequireLogin 仅允许以指定身份之一登录的请求
func RequireLogin(next http.Handler, roles ...session.Role) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, role := range roles {
			if id, ok := session.CurrentID(r, role); ok {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
				return
			}
		}
		Error(w, NotLogin)
	})
}

// AccessLog 记录请求。不输出 Cookie 和参数，避免泄露登录凭证。
func AccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Microsecond))
	})
}

// Recover 防止处理函数 panic 时连接被直接断开
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("panic: %v\n%s", err, debug.Stack())
				Error(w, "系统错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
