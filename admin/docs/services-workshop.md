# 用 Go、Gin、GORM、MySQL 和 Redis 手写一个后台服务

目标是用现成的 Umi 页面登录、新增一位用户，然后亲眼看到两件事：MySQL 里多了一行用户记录，Redis 里多了一个带过期时间的登录会话。最后修改管理员密码，验证两台浏览器里的旧会话一起失效。

在 `admin/services-practice/` 里写自己的代码，`admin/services/` 放参考实现。每课先独立写到验收点，遇到具体问题再打开课末对应的文件。建议准备三个终端，分别运行 Go 服务、执行 curl 和数据库命令、运行前端。教程中的 Compose 命令假设当前目录是 `admin/services-practice`，所以都用 `-f ../compose.yaml` 指定配置。

## 第 0 课 · 确认分层，接通两个真实服务

智剪从 `service/cmd/api` 启动，通过 `internal/app` 装配服务，在 `internal/httpapi` 注册 Gin 路由，在 `internal/modules` 实现业务，用 `internal/platform` 封装基础设施。本练习保留这些边界。先在纸上追踪一条请求：

```text
Umi /users → /api/users → Gin 鉴权 → Redis 查 Cookie 对应的会话
                                     ↓
                                MySQL 确认管理员和会话版本
                                     ↓
                          users.List → GORM → MySQL → JSON
```

从仓库根目录开始：

```sh
cd admin/services-practice
go version
go list -m
docker compose -f ../compose.yaml up -d --wait
docker compose -f ../compose.yaml ps
```

仓库已经有练习用的 `go.mod`，保留它。用 `go list -m` 输出的模块名作为自己代码的 import 前缀，当前是 `example.com/admin/services-practice`。参考答案使用 `example.com/admin/services`。从全新目录重做时，先运行 `go mod init example.com/admin/services-practice`。参考服务的 Go 版本要求见[依赖清单](../services/go.mod)，练习目录按自己的 go.mod 选择工具链。

Compose 将 MySQL 和 Redis 的端口分别映射到回环地址的 13306 和 16379。运行以下命令，从两个服务内部各做一次实际请求。MySQL 提示输入密码时，填本地练习账号的密码 `workshop-local-pass`。

```sh
docker compose -f ../compose.yaml exec mysql mysql -uworkshop -p admin_workshop -e "SELECT DATABASE(), VERSION()"
docker compose -f ../compose.yaml exec redis redis-cli PING
```

**验收**　MySQL 返回 `admin_workshop` 和服务器版本，Redis 返回 `PONG`。Compose 已将参考版的 users 表建在 admin_workshop。为了能从空表结构练起，再准备一个自己的数据库。下面命令会提示输入本机 Compose 的 MySQL root 密码 `workshop-local-root`。

```sh
docker compose -f ../compose.yaml exec mysql mysql -uroot -p -e "CREATE DATABASE IF NOT EXISTS adminpractice CHARACTER SET utf8mb4; GRANT ALL PRIVILEGES ON adminpractice.* TO 'workshop'@'%';"
```

在运行 Go 的终端设置连接参数，后续各课继续用这个终端。给练习库配上独立的 Redis 前缀，使参考版的 Cookie 与这里的会话互相隔离。

```sh
export ADMIN_MYSQL_DSN='workshop:workshop-local-pass@tcp(127.0.0.1:13306)/adminpractice?charset=utf8mb4&parseTime=true&loc=UTC'
export ADMIN_REDIS_ADDR='127.0.0.1:16379'
export ADMIN_REDIS_PREFIX='practice'
```

使用已有 MySQL 和 Redis 时，把 DSN 中的账号、地址和库名以及 Redis 的地址、密码、键前缀换成你自己的练习环境。先建一个独立的 `utf8mb4` 数据库，将本项目的迁移应用到该库。共用一个 Redis 实例的不同后台应使用不同前缀。对照[本地服务配置](../compose.yaml)。

## 第 1 课 · 手写第一个 Gin 接口

建 `cmd/api/main.go`，这一版只用于练习路由，不需要登录。让 Gin 监听 8088，给 GET 请求返回 JSON：

```go
package main

import (
    "log"
    "net/http"

    "github.com/gin-gonic/gin"
)

func main() {
    router := gin.New()
    router.Use(gin.Recovery())
    router.GET("/api/ping", func(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{"message": "pong"})
    })
    log.Fatal(router.Run("127.0.0.1:8088"))
}
```

```sh
mkdir -p cmd/api migrations internal/app internal/config internal/httpapi
mkdir -p internal/modules/users internal/modules/auth internal/platform
go get github.com/gin-gonic/gin@v1.12.0
go run ./cmd/api
```

**验收**　另开终端执行 `curl -i http://127.0.0.1:8088/api/ping`，确认状态码 200、JSON 响应头和 pong。按 Ctrl-C 停服务。后面将入口改成 `main → 读取配置 → app.Run`，让 HTTP 函数专心处理请求。每次改完 Go 代码都要重新运行服务。

## 第 2 课 · 用 MySQL 定义用户，再让 GORM 连进去

先写建表 SQL，再写 Go 结构体。在这个项目里，一个用户有不可复用的数字 ID、可搜索的用户名和显示名、bcrypt 密码哈希、状态、管理员标记、会话版本号、创建时间。下笔前预测两种结果：新增 `Lin` 后再新增 `lin` 会怎样？多个实例同时首次启动时，数据库凭什么最多保留一个管理员？

1. 用 InnoDB、`BIGINT AUTO_INCREMENT` 主键和 `utf8mb4` 编码。用户名用大小写不敏感的排序规则和唯一索引，长度最多 32。显示名最长 64 个字符。哈希存入独立列，状态限定为 `active` 或 `disabled`。
2. 给管理员身份加上数据库唯一约束，同时让多行普通用户可以共存。试着用 MySQL 唯一索引允许多个 NULL 的规则来设计。会话版本号设为整数并给初始值，稍后改密时递增。
3. 把 SQL 保存在版本控制中。先把自己的迁移命名为 `migrations/001_users.sql`，用 MySQL 客户端执行，接着运行 `SHOW CREATE TABLE users` 和 `SHOW INDEX FROM users`。先看真实约束，再写对应的 GORM 映射。
4. 在 `internal/platform/mysql/db.go` 封装连接。引入 `gorm.io/driver/mysql` 和 `gorm.io/gorm`，用 `gorm.Open` 建连接，从 `db.DB()` 取出底层连接池，设置最大打开数、空闲数和连接生命周期。启动阶段用可超时的 context 检查连通性。调用者在服务结束时关闭连接池。

```sh
go get gorm.io/gorm@v1.31.2 gorm.io/driver/mysql@v1.6.0
```

把下面这个片段放进一个返回 error 的临时连接检查函数里，`ctx` 和 `dsn` 由调用者传入。独立检查结束就关闭连接池。正式的 Open 将长生命周期的连接交给 app 管理，由 app 在退出时关闭。开启 TranslateError 后，MySQL 的重复键错误可以通过 `errors.Is(err, gorm.ErrDuplicatedKey)` 识别。

```go
db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{TranslateError: true})
if err != nil {
    return err
}
pool, err := db.DB()
if err != nil {
    return err
}
defer pool.Close()
return pool.PingContext(ctx)
```

在 `services-practice` 下执行你的 SQL。这里用容器已配置的练习账号连接，不需要在主机安装 mysql 客户端。

```sh
docker compose -f ../compose.yaml exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u "$MYSQL_USER" adminpractice' < migrations/001_users.sql
docker compose -f ../compose.yaml exec mysql mysql -uworkshop -p adminpractice -e 'SHOW CREATE TABLE users; SHOW INDEX FROM users;'
```

去 `SHOW CREATE TABLE` 的输出里找到下面两行。普通账号的 admin_slot 为 NULL，可以存在多个；管理员的 admin_slot 总是 1，两个并发 INSERT 只有一个能成功。

```sql
admin_slot TINYINT GENERATED ALWAYS AS (IF(is_admin, 1, NULL)) STORED,
UNIQUE KEY uk_users_admin_slot (admin_slot)
```

写 GORM 模型时，若内部类型命名为 `record`，GORM 默认会猜表名 records。显式实现 `func (record) TableName() string { return "users" }`，以 `time.Time` 接收 DATETIME，公开 DTO 再把时间格式化为 RFC 3339。对照[MySQL DDL](../services/migrations/001_users.sql)和[连接池](../services/internal/platform/mysql/db.go)。

**验收**　服务能连接刚建好的库。把 DSN 的端口临时改成一个空闲端口再启动一次，预期得到连接失败并退出。恢复正确端口。能用 mysql 命令连上、Go 查询时间列却报 Scan 错误时，检查 DSN 的 `parseTime=true` 和 Go 字段类型。

## 第 3 课 · 创建第一个管理员，让重复启动可重试

在 `internal/modules/users` 写 `Service`，构造函数接收 `*gorm.DB`。把持久化模型和返回给浏览器的 `User` 分开。返回对象只含 `id`、`username`、`displayName`、`status`、`createdAt`。在 `internal/config/config.go` 读取环境变量，在 app 中先连接依赖，再初始化管理员，最后开始监听。

```sh
go get golang.org/x/crypto/bcrypt@v0.48.0
export ADMIN_USERNAME=admin
export ADMIN_PASSWORD='Practice-Admin-42'
```

这个示例密码用于本机练习库和后续 curl。自己实现 `Bootstrap(ctx, username, password)`，按下面的顺序检查：

1. 先看是否已经有管理员。已有时直接成功返回，启动变量仅在首次创建时使用。
2. 检查用户名是否满足 `^[A-Za-z0-9_.-]{3,32}$`。密码长度按 UTF-8 **字节数**检查，为 8–72 字节。用 `bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)` 生成哈希，处理错误后再入库。
3. 用 GORM 的 `Create` 插入管理员。让唯一索引处理同时创建的竞争。遇到重复键后重新确认管理员确实存在，其他错误返回给调用者。

把前三课串起来。让 `cmd/api/main.go` 调用 `app.Run(config.Load())`。`Run` 暂时保留 ping 路由，在启动它之前完成下面几步。之后把 `users.New(db)` 得到的同一个对象交给认证模块与 HTTP 层：

```go
db, err := mysql.Open(ctx, cfg.MySQLDSN)
if err != nil {
    return err
}
pool, err := db.DB()
if err != nil {
    return err
}
defer pool.Close()
userService := users.New(db)
if err := userService.Bootstrap(ctx, cfg.AdminUsername, cfg.AdminPassword); err != nil {
    return err
}
// 接下来启动本课的 ping 服务，使连接池保持打开。
```

这里的 mysql 包指你编写的 `internal/platform/mysql`。用 `go run ./cmd/api` 启动，然后另开终端连接 `adminpractice` 库进行验收。

**验收**　首次启动后，在 MySQL 客户端执行以下查询。按 Ctrl-C 结束服务，执行 `unset ADMIN_PASSWORD` 并再次启动。原管理员和密码仍应有效。

```sql
SELECT id, username, display_name, status, session_version FROM users ORDER BY id;
SELECT COUNT(*) FROM users;
```

当库最初为空时，两次启动后都应只有一行。接着用 GORM 创建一名普通用户并尝试大小写变体的同名账号，确认唯一索引生效。对照[用户模块](../services/internal/modules/users/service.go)和[启动装配](../services/internal/app/run.go)。

## 第 4 课 · 在 Redis 签发、验证和撤销会话

```sh
go get github.com/redis/go-redis/v9@v9.22.0
```

用 `redis.NewClient` 读入地址和可选密码，用带超时的 `Ping(ctx)` 在启动时确认 Redis 可用。把 Redis 客户端和用户查询能力传给 auth 模块。先完成三个 Go 方法 `Login`、`Current`、`Logout`，下一课再将它们接到 Gin。

| 操作 | MySQL / GORM | Redis |
| --- | --- | --- |
| 登录 | 按用户名查询启用的管理员，用 bcrypt 核对密码，同时取出当前会话版本 | 生成随机令牌，将用户 ID 和刚验证的版本写入一个带 8 小时 TTL 的键 |
| 识别当前用户 | 按用户 ID 检查身份、状态和版本 | 对 Cookie 令牌求摘要，GET 对应键。键不存在或已过期时返回未登录 |
| 退出 | 无须修改用户 | 按当前令牌的摘要 DEL 一个键 |
| 管理员改密 | 在同一次更新中写新哈希并递增会话版本 | 先前签发的所有令牌在下次鉴权时失效，旧键到期自动回收 |

练习第一步是算出键。用 `crypto/rand` 生成 32 字节，Base64 URL 编码为 Cookie 值。对这个字符串做 SHA-256，按十六进制编码，键为 `<前缀>:session:<摘要>`。示意代码中的 `payload` 是序列化后的用户 ID 和版本：

```go
digest := sha256.Sum256([]byte(token))
key := fmt.Sprintf("%s:session:%x", prefix, digest)
err := client.Set(ctx, key, payload, 8*time.Hour).Err()
```

一次 SET 同时指定 TTL，写入成功后才能给浏览器发 Cookie。读取时要区分 `redis.Nil` 和 Redis 连接错误，前者表示需要重新登录，后者表示依赖故障。MySQL 的版本比较解决了一个竞态：即使请求 A 用旧密码验证通过，而请求 B 在 A 写入 Redis 前完成改密，A 存进去的旧版本也不能再通过鉴权。

**验收**　可以先在模块测试中调用登录两次，取得不同的令牌。退出其中一个，另一个仍然可用。下一课接好 HTTP 后，用 `redis-cli` 亲自观察键和值。对照[Redis 客户端](../services/internal/platform/rediscache/client.go)和[认证模块](../services/internal/modules/auth/service.go)。

## 第 5 课 · 用 Gin 接好登录、当前用户和退出

在 `internal/httpapi` 增加 `New(authService, userService)`。用 `router.Group("/api")` 组织路由，为需要登录的路由加鉴权中间件。中间件读 Cookie，调用 `auth.Current`，失败时调用 `c.Abort()` 并写错误响应，成功时通过 Gin context 把当前用户交给后面的 handler。操作人 ID 来自认证结果。

| 方法和路径 | 输入 | 成功结果 |
| --- | --- | --- |
| POST /api/auth/login | JSON 的 username、password | 200，`{"data":用户}` 和 Set-Cookie |
| GET /api/auth/me | 会话 Cookie | 200，`{"data":用户}` |
| POST /api/auth/logout | 会话 Cookie | 204，清除 Cookie 并使 Redis 键失效 |

登录 Cookie 使用 `admin_session`、`Path=/`、`HttpOnly`、`SameSite=Strict` 和八小时有效期。统一输出 `{"error":"原因"}`。账号或密码不正确、Cookie 缺失或失效应返回 401。依赖不可用应返回服务错误。对 JSON 输入限制体积并校验 Content-Type。开发时由 Umi 代理同源请求。

先在 `internal/httpapi/router.go` 写出最小的一组路由。这里的 `a` 是持有 auth 和 users 服务的 API 对象。鉴权中间件用 `c.Set("adminUser", user)` 存入已验证用户，再调用 `c.Next()`。后面的更新和删除 handler 从同一处取操作人。

```go
api := router.Group("/api")
api.POST("/auth/login", a.login)
api.POST("/auth/logout", a.logout)
protected := api.Group("", a.requireAdmin)
protected.GET("/auth/me", a.me)
```

在 app 中用 `rediscache.Open(ctx, cfg.RedisAddr, cfg.RedisPassword)` 取得客户端，退出时关闭它。`auth.New(userService, cache, cfg.RedisPrefix)` 取得认证服务，再把 `httpapi.New(authService, userService)` 交给 HTTP server 监听。这时可以撤掉第 1 课的临时 ping 路由。

服务监听后，在**一个新的终端**执行下面的命令，并在后面几课复用该终端的变量。示例假定你用第 3 课的密码初始化了一个新库。

```sh
api=http://127.0.0.1:8088/api
jar="$(mktemp)"
curl -i "$api/auth/me"
curl -i -c "$jar" -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"Practice-Admin-42"}' "$api/auth/login"
curl -i -b "$jar" "$api/auth/me"
```

**验收**　依次得到 401、200、200。从 `admin/services-practice` 运行下面的命令，定位**刚才这个 Cookie** 对应的键。在一个有多次登录的库里，这比任选一个键更容易验证退出是否只影响当前会话。以下示例使用第 0 课设置的键前缀 `practice`，命令中的 shasum 用于计算 SHA-256。

```sh
token=$(awk '$6=="admin_session" {print $7}' "$jar")
digest=$(printf '%s' "$token" | shasum -a 256 | cut -d ' ' -f 1)
key="practice:session:$digest"
docker compose -f ../compose.yaml exec -T redis redis-cli GET "$key"
docker compose -f ../compose.yaml exec -T redis redis-cli TTL "$key"
```

GET 应显示用户 ID 和版本，例如 `{"userId":1,"version":1}`。刚登录的 TTL 应在 1–28800 秒之间。退出前可以先保留会话做下一课的练习。对照 [Gin 路由](../services/internal/httpapi/router.go)和[认证 handler](../services/internal/httpapi/auth.go)。

## 第 6 课 · 用 GORM 写新增、筛选和分页

先实现 `Create(ctx, input)`，再接 `POST /api/users`。输入含 username、displayName、password、status。复用第 3 课的校验，显示名去除首尾空白后按 Unicode 字符计数，为 1–64 个字符。服务端赋予普通用户身份。用 GORM 创建记录后从模型转为公开 DTO，返回 201。把用户名唯一索引冲突映射为 409。

实现 `List(ctx, q, status, page, pageSize)` 并接 `GET /api/users`。先处理成功案例，再处理没有匹配项的情况：

1. 从 `c.Query` 读取参数，页码默认 1，每页默认 10，上限 100。无效状态或分页返回 400。
2. 用 `Where("status = ?", status)` 绑定状态。搜索用户名或显示名时，要让 `%` 和 `_` 也能作为普通字符被搜索。可以用 MySQL 的 `LOCATE(?, username) > 0` 表达字面子串匹配。始终把搜索词作为参数传给 GORM。
3. 将筛选条件复用于 `Count(&total)` 和 `Order("id DESC").Limit(size).Offset((page-1)*size).Find(&rows)`。总数在分页前统计。通过同一个读事务取得一致的总数和记录。
4. 输出 `{"data":{"items":[...],"total":n}}`。空列表返回空数组。没有匹配项的普通列表查询仍返回 200。

先单独写好这段分页查询，再把它放进只读事务。这里的 `tx` 是事务中的 GORM 连接，`total` 和 `rows` 是待填充的结果；这一页的长度由 `len(rows)` 给出，所有匹配记录的数量由 `total` 给出。

```go
query := tx.Model(&record{})
if status != "" {
    query = query.Where("status = ?", status)
}
if q != "" {
    query = query.Where("(LOCATE(?, username) > 0 OR LOCATE(?, display_name) > 0)", q, q)
}
var total int64
if err := query.Count(&total).Error; err != nil {
    return err
}
var rows []record
err := query.Select("id, username, display_name, status, created_at").
    Order("id DESC").Limit(size).Offset((page-1)*size).Find(&rows).Error
```

收到 err 时回滚事务。查询成功时，逐行调用公开模型转换函数填充 items，再把结果交给 handler。把 `q` 换成百分号，在数据库里查不到含百分号的名字时应得到空列表。

```sh
create='{"username":"lin.demo","displayName":"小林","password":"Member-pass-42","status":"active"}'
curl -i -b "$jar" -H 'Content-Type: application/json' -d "$create" "$api/users"
curl -i -b "$jar" -H 'Content-Type: application/json' -d "$create" "$api/users"
curl -sS -b "$jar" "$api/users?q=lin.demo&status=active&page=1&pageSize=1"
curl -sS -b "$jar" "$api/users?q=lin.demo&status=active&page=2&pageSize=1"
```

**验收**　两次新增依次返回 201 和 409。第一页有一项，第二页为空，total 都等于 1。记下新建普通用户的 ID。用 mysql 客户端执行 `SELECT id, username, display_name FROM users ORDER BY id DESC;`，核对接口返回的 ID。

## 第 7 课 · 在一个 MySQL 事务里修改用户与会话版本

路由为 `PATCH /api/users/:id` 和 `DELETE /api/users/:id`。从 `c.Param("id")` 取正整数。给 PATCH 的可选字段使用指针，例如 `Password *string`。省略 password 时保留原哈希，显式提交空密码应报 400。

1. 校验目标和操作人。禁止删除或停用当前管理员，返回 409。不存在的用户返回 404。先在 Go 中验证输入并计算新密码哈希，缩短持有数据库锁的时间。
2. 用 `db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { ... })` 执行更新。用字段白名单构造 `map[string]any`，只提交允许更改的列。用锁定行或原子表达式处理并发修改。
3. 当密码变化或账号被停用时，将 `gorm.Expr("session_version + 1")` 和其余变更写在同一事务中。认证模块每次请求都会检查这个版本。此设计不需要在改密事务里遍历 Redis，也能在提交后拒绝所有旧凭据。
4. 返回更新后的公开字段。DELETE 成功后返回 204。对普通用户的重复删除应返回 404。

在 curl 终端输入上课创建的**普通用户** ID：

```sh
read -r id
curl -i -X PATCH -b "$jar" -H 'Content-Type: application/json' \
  -d '{"displayName":"小林同学","status":"disabled"}' "$api/users/$id"
curl -sS -b "$jar" "$api/users?q=lin.demo&status=disabled"
curl -i -X DELETE -b "$jar" "$api/users/$id"
curl -i -X DELETE -b "$jar" "$api/users/$id"
```

**验收一**　返回的新状态为 disabled，筛选可命中，连续两次删除得到 204 和 404。

**验收二**　退出、改密各验证一次。先执行 `curl -i -X POST -b "$jar" "$api/auth/logout"`，再用旧 jar 请求 me，依次得到 204 和 401。对第 5 课的键执行 TTL，应返回 -2。然后分别登录两次，用 `-c` 保存为两个 Cookie 文件，记录 MySQL 中管理员的 `session_version`。用第一个会话修改自己的密码，检查版本号增大，再用两个旧 Cookie 分别请求 me，都应返回 401。用新密码登录应返回 200。对照[用户业务方法](../services/internal/modules/users/service.go)和[用户 handler](../services/internal/httpapi/users.go)。

## 第 8 课 · 在真实 MySQL 和 Redis 上回归，再接前端

第一条测试可以从“未登录请求不能读用户列表”开始。用 `httptest.NewRequest` 和 `httptest.NewRecorder`，将请求交给 Gin 的 `ServeHTTP`，断言状态码是 401。然后逐步补上会触及真实依赖的断言：

| 场景 | 验收条件 |
| --- | --- |
| 用户名重复、分页、状态筛选 | 从 MySQL 的唯一索引、排序和过滤得到预期的 409、items 和 total |
| 两次登录、其中一个退出、另一个到期 | 退出只撤销一个令牌，Redis 的 TTL 到期后另一个令牌也得到 401 |
| 重启服务或重新连接数据库 | 能读回先前创建的用户，原来的管理员凭据仍然有效 |
| 改密码 | 同一管理员此前签发的所有会话都返回 401 |

参考实现的集成测试会创建名字随机的临时 MySQL 库、执行同一份迁移，并为 Redis 会话使用独立前缀。清理仅作用于本次测试的数据。下面在**参考服务**上运行一遍，然后回练习目录用自己的实现补齐同样的断言。使用第 0 课 Compose 的本机测试管理员来获得临时建库权限。

```sh
cd ../services
export ADMIN_TEST_MYSQL_DSN='root:workshop-local-root@tcp(127.0.0.1:13306)/'
export ADMIN_TEST_REDIS_ADDR='127.0.0.1:16379'
go test -v -count=1 ./...
go vet ./...
```

确认用户管理、会话生命周期、重连和并发初始化四个存储用例均显示 PASS。两项测试连接变量均未设置时，会跳过真实存储测试，仍运行 HTTP 边界测试。可以对照[测试环境装配](../services/internal/httpapi/integration_test.go)和[接口断言](../services/internal/httpapi/router_test.go)。

**联调。** 保持自己的 Go 服务运行，在第三个终端从仓库根目录执行：

```sh
cd admin/web
corepack pnpm install --frozen-lockfile
corepack pnpm dev
```

打开[本地后台](http://127.0.0.1:5173)，登录后创建一名用户。重启 Go 服务并刷新浏览器，检查当前身份和用户记录。退出后在网络面板里看 `GET /api/auth/me` 恢复为 401。完成练习可从 `admin/` 执行 `docker compose stop`；下次 `docker compose up -d --wait` 会复用原有数据卷。

### 出错时先定位哪一层

| 现象 | 检查方法 |
| --- | --- |
| MySQL 报 Access denied 或 Unknown database | 用同一账号和库名通过 mysql 客户端登录，分别核对 MySQL 用户、授权和 DSN。MySQL 账号密码与后台管理员密码用途不同 |
| MySQL 报 users 表不存在 | 用 `SELECT DATABASE()` 确认库，再执行版本控制中的建表 SQL。Compose 初始化脚本只会在空数据卷首次启动时运行 |
| Redis 连接失败或 NOAUTH | 用对应实例的 redis-cli 测试 PING，设置 ADMIN_REDIS_ADDR 和可选的 ADMIN_REDIS_PASSWORD |
| 登录成功，刷新后却是 401 | 核对 Cookie 的域名、路径和 Redis 前缀，检查对应键的 TTL，以及会话中版本与 MySQL 当前版本是否相同 |
| curl 正常而网页连不到服务 | 核对 Umi 的 API_TARGET 和 Go 的 ADMIN_ADDR。前端默认为 5173，后端默认为 8088 |
