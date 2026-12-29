package handler

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"reggie_take_ut/internal/global"
	"reggie_take_ut/pkg/idgen"
	"reggie_take_ut/pkg/types"
)

// 移动端菜单（菜品、套餐列表）的缓存。
//
// 缓存键带版本号，菜单变更时换一个新版本，旧数据自然过期。读取方在查库之前取版本号，
// 所以并发变更时，查到的旧数据只会写进旧版本，不会污染新缓存。
// 缓存读写失败都不影响业务，直接查库。
const (
	menuTTL        = 30 * time.Minute
	menuVersionTTL = 24 * time.Hour // 必须大于 menuTTL
	menuVersionKey = "reggie:menu:version"
)

// cachedMenu 先查缓存，未命中时调用 load 并写入缓存
func cachedMenu[T any](ctx context.Context, name string, load func() (T, error)) (T, error) {
	version, _, err := global.Cache.Get(ctx, menuVersionKey)
	if err != nil {
		log.Printf("读取菜单缓存失败: %v", err)
		return load()
	}
	key := "reggie:menu:" + version + ":" + name
	if s, ok, err := global.Cache.Get(ctx, key); err == nil && ok {
		var v T
		if json.Unmarshal([]byte(s), &v) == nil {
			return v, nil
		}
	}
	v, err := load()
	if err != nil {
		return v, err
	}
	if b, err := json.Marshal(v); err == nil {
		if err := global.Cache.Set(ctx, key, string(b), menuTTL); err != nil {
			log.Printf("写入菜单缓存失败: %v", err)
		}
	}
	return v, nil
}

// menuChanged 在菜品、套餐或分类变更提交后调用，使菜单缓存失效；err 原样返回
func menuChanged(ctx context.Context, err error) error {
	if err != nil {
		return err
	}
	// 数据库已提交，即使客户端此时断开也要完成失效
	ctx = context.WithoutCancel(ctx)
	if e := global.Cache.Set(ctx, menuVersionKey, types.ID(idgen.Next()).String(), menuVersionTTL); e != nil {
		log.Printf("清除菜单缓存失败，最长 %s 后更新: %v", menuTTL, e)
	}
	return nil
}
