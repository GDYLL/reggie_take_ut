// Package global 保存进程级共享资源，由 config.InitConfig 初始化。
package global

import (
	"context"

	"gorm.io/gorm"

	"reggie_take_ut/pkg/cache"
)

var (
	DB    *gorm.DB
	Cache cache.Cache
	// ImageDir 是图片存放目录，相对路径以项目根目录为准
	ImageDir string
	// SendSMS 发送验证码
	SendSMS func(ctx context.Context, phone, code string) error
)
