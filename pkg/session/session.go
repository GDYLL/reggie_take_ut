// Package session 用签名 Cookie 保存登录状态。
// 管理端员工和移动端用户使用不同的 Cookie，可在同一浏览器中同时登录。
package session

import (
	"crypto/rand"
	"errors"
	"net/http"

	"github.com/gorilla/sessions"

	"reggie_take_ut/pkg/types"
)

type Role string

const (
	Employee Role = "employee"
	User     Role = "user"
)

const maxAge = 86400 // 1天

var store *sessions.CookieStore

// Init 设置签名密钥；secret 为空时随机生成
func Init(secret string) error {
	key := []byte(secret)
	if secret == "" {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return err
		}
	} else if len(key) < 32 {
		return errors.New("session.secret 至少需要 32 个字符")
	}
	store = sessions.NewCookieStore(key)
	store.Options = &sessions.Options{
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	store.MaxAge(maxAge)
	return nil
}

func cookieName(role Role) string { return "reggie_" + string(role) }

func Login(w http.ResponseWriter, r *http.Request, role Role, id types.ID) error {
	// 旧 Cookie 解不开时 Get 仍会返回可用的新 session
	s, _ := store.Get(r, cookieName(role))
	s.Values["id"] = int64(id)
	return s.Save(r, w)
}

func Logout(w http.ResponseWriter, r *http.Request, role Role) error {
	s, _ := store.Get(r, cookieName(role))
	clear(s.Values)
	s.Options.MaxAge = -1
	return s.Save(r, w)
}

// CurrentID 返回已登录者的 ID
func CurrentID(r *http.Request, role Role) (types.ID, bool) {
	s, err := store.Get(r, cookieName(role))
	if err != nil {
		return 0, false
	}
	id, ok := s.Values["id"].(int64)
	return types.ID(id), ok && id > 0
}
