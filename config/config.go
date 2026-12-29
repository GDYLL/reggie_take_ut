package config

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/spf13/viper"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"

	"reggie_take_ut/internal/global"
	"reggie_take_ut/pkg/cache"
	"reggie_take_ut/pkg/session"
)

// InitConfig 读取 config/config.yml 并初始化数据库、缓存和 session。
// 任何配置项都能用环境变量覆盖，例如 database.mysql.datasource.password
// 对应 REGGIE_DATABASE_MYSQL_DATASOURCE_PASSWORD。
func InitConfig() error {
	viper.SetConfigName("config")
	viper.SetConfigType("yml")
	viper.AddConfigPath("./config")
	viper.SetEnvPrefix("REGGIE")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		return fmt.Errorf("读取配置失败（请在项目根目录启动）: %w", err)
	}

	if err := session.Init(viper.GetString("session.secret")); err != nil {
		return err
	}
	if err := initMysql(); err != nil {
		return fmt.Errorf("连接 MySQL 失败: %w", err)
	}
	initCache()
	return nil
}

func initMysql() error {
	const prefix = "database.mysql.datasource."
	c := mysqldriver.NewConfig()
	c.Net = "tcp"
	c.Addr = viper.GetString(prefix+"host") + ":" + viper.GetString(prefix+"port")
	c.User = viper.GetString(prefix + "username")
	c.Passwd = viper.GetString(prefix + "password")
	c.DBName = viper.GetString(prefix + "dbname")
	c.ParseTime = true
	c.ClientFoundRows = true // 让 RowsAffected 表示匹配行数，值未变化时不会误判为记录不存在
	c.Loc = time.Local
	c.Collation = "utf8mb4_general_ci"

	db, err := openDB(c.FormatDSN())
	if err != nil {
		return err
	}
	global.DB = db
	log.Println("连接数据库成功")
	return nil
}

// openDB 按项目约定（单数表名、唯一键冲突转换为 gorm.ErrDuplicatedKey）打开数据库
func openDB(dsn string) (*gorm.DB, error) {
	return gorm.Open(mysql.Open(dsn), &gorm.Config{
		// 不输出 SQL 参数，避免手机号、密码摘要进入日志
		Logger: logger.New(log.Default(), logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
		}),
		TranslateError: true,
		NamingStrategy: schema.NamingStrategy{SingularTable: true},
	})
}

func initCache() {
	c := redis.NewClient(&redis.Options{
		Addr:     viper.GetString("database.redis.host") + ":" + viper.GetString("database.redis.port"),
		Password: viper.GetString("database.redis.password"),
		DB:       viper.GetInt("database.redis.database"),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := c.Ping(ctx).Err(); err != nil {
		_ = c.Close()
		log.Printf("Redis 不可用，验证码改存内存: %v", err)
		global.Cache = cache.NewMemory()
		return
	}
	log.Println("连接 Redis 成功")
	global.Cache = cache.NewRedis(c)
}
