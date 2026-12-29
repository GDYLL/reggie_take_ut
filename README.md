# 瑞吉外卖（Go 版）

用 Go 标准库 `net/http` 和 GORM 重写的瑞吉外卖，前端页面沿用原 Java 项目。

- 管理端：员工、分类、菜品、套餐、订单管理，图片上传
- 移动端：验证码登录、点餐、购物车、地址簿、下单、历史订单、再来一单

## 运行

需要 Go 1.22+ 和 MySQL；Redis 可选，连不上时验证码和菜单缓存存在进程内存里。

```bash
# 建库并导入数据。注意：脚本会先删除 reggie 库中的同名表
mysql -uroot -p --default-character-set=utf8mb4 < static/db_reggie.sql

# 在项目根目录启动
go run ./cmd
```

- 管理端：http://localhost:8080/backend/page/login/login.html，账号 `admin`，密码 `123456`
- 移动端：http://localhost:8080/front/page/login.html，验证码打印在服务端日志里

新增员工的初始密码是 `123456`。

## 配置

默认值在 `config/config.yml`，可用 `REGGIE_` 前缀的环境变量覆盖：

```bash
REGGIE_DATABASE_MYSQL_DATASOURCE_PASSWORD=xxx REGGIE_SESSION_SECRET=至少32个字符 go run ./cmd
```

不设置 `REGGIE_SESSION_SECRET` 时每次启动随机生成，重启后需要重新登录。

启用阿里云短信：在 `config.yml` 填写 `sms.sign-name` 和 `sms.template-code`（模板变量名须为 `code`），
把 `sms.enabled` 改为 `true`，再用环境变量 `REGGIE_SMS_ACCESS_KEY_ID`、`REGGIE_SMS_ACCESS_KEY_SECRET` 设置密钥。

移动端菜品和套餐列表缓存 30 分钟，在管理端修改后立即失效。直接改数据库则要等缓存过期或重启服务并清空 Redis。

## 目录

```
cmd/               入口
config/            配置读取，MySQL、Redis 初始化
internal/router    路由及每条路由允许的身份
internal/handler   业务逻辑
internal/model     表结构和接口数据结构
pkg/cache          Redis / 内存缓存
pkg/sms            阿里云短信
pkg/types          ID、金额、时间的 JSON 与数据库转换
static/            前端页面、图片和建表脚本
```

金额单位：`dish.price`、`setmeal.price` 是分，购物车和订单的 `amount` 是元。

## 测试

集成测试会写数据库，请使用单独的库，库名必须以 `_test` 结尾：

```bash
sed 's/exists reggie;/exists reggie_test;/; s/^USE reggie;/USE reggie_test;/' static/db_reggie.sql \
  | mysql -uroot -p --default-character-set=utf8mb4
REGGIE_TEST=1 REGGIE_DATABASE_MYSQL_DATASOURCE_DBNAME=reggie_test go test ./...
```

## 尚未实现

- 支付：下单后直接进入"待派送"
