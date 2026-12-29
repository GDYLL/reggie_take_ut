// Package global 保存进程级共享资源，由 config.InitConfig 初始化。
package global

import (
	"gorm.io/gorm"

	"reggie_take_ut/pkg/cache"
)

var (
	DB    *gorm.DB
	Cache cache.Cache
)
