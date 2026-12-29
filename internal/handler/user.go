package handler

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

	"reggie_take_ut/internal/global"
	"reggie_take_ut/internal/model"
	"reggie_take_ut/pkg/idgen"
	"reggie_take_ut/pkg/session"
	"reggie_take_ut/pkg/types"
)

type UserController struct{}

const (
	codeTTL      = 5 * time.Minute
	codeInterval = time.Minute
	maxAttempts  = 5
)

func codeKey(phone string) string     { return "reggie:code:" + phone }
func attemptKey(phone string) string  { return "reggie:code:attempt:" + phone }
func intervalKey(phone string) string { return "reggie:code:interval:" + phone }

func (UserController) SendMsg(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ Phone string }
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	if !phonePattern.MatchString(in.Phone) {
		return nil, fail("手机号码不合法")
	}
	ctx := r.Context()
	n, err := global.Cache.Incr(ctx, intervalKey(in.Phone), codeInterval)
	if err != nil {
		return nil, err
	}
	if n > 1 {
		return nil, fail("获取验证码过于频繁，请稍后再试")
	}
	v, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return nil, err
	}
	code := fmt.Sprintf("%06d", v)
	if err := global.Cache.Set(ctx, codeKey(in.Phone), code, codeTTL); err != nil {
		return nil, err
	}
	if err := global.Cache.Del(ctx, attemptKey(in.Phone)); err != nil {
		return nil, err
	}
	if err := global.SendSMS(ctx, in.Phone, code); err != nil {
		log.Printf("发送验证码失败: %v", err)
		_ = global.Cache.Del(ctx, codeKey(in.Phone), intervalKey(in.Phone)) // 允许立即重试
		return nil, fail("验证码发送失败，请稍后再试")
	}
	return "验证码已发送", nil
}

// Login 校验验证码并登录，首次登录的手机号自动注册
func (UserController) Login(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ Phone, Code string }
	if err := decode(w, r, &in); err != nil {
		return nil, err
	}
	if !phonePattern.MatchString(in.Phone) {
		return nil, fail("手机号码不合法")
	}
	ctx := r.Context()
	want, ok, err := global.Cache.Get(ctx, codeKey(in.Phone))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fail("验证码已失效，请重新获取")
	}
	n, err := global.Cache.Incr(ctx, attemptKey(in.Phone), codeTTL)
	if err != nil {
		return nil, err
	}
	if n > maxAttempts {
		_ = global.Cache.Del(ctx, codeKey(in.Phone))
		return nil, fail("验证码错误次数过多，请重新获取")
	}
	if strings.TrimSpace(in.Code) != want {
		return nil, fail("验证码错误")
	}

	var user model.User
	db := global.DB.WithContext(ctx)
	err = db.Where("phone = ?", in.Phone).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		user = model.User{ID: types.ID(idgen.Next()), Phone: in.Phone, Status: model.StatusOn}
		err = db.Create(&user).Error
	}
	if err != nil {
		return nil, err
	}
	if user.Status != model.StatusOn {
		return nil, fail("账号已禁用")
	}
	if err := global.Cache.Del(ctx, codeKey(in.Phone), attemptKey(in.Phone)); err != nil {
		return nil, err
	}
	return user, session.Login(w, r, session.User, user.ID)
}

func (UserController) Logout(w http.ResponseWriter, r *http.Request) (any, error) {
	return "退出成功", session.Logout(w, r, session.User)
}
