# 手写 services：从空目录到前后端联调

这份练习面向已经写过 Go 的结构体、方法和错误处理，第一次想把它们拼成后台服务的人。终点是用旁边现成的 `web/` 登录，添加一名用户，重启 Go 进程后依然能查到他。

每一课先读“动手”，合上参考实现，写到能通过本课的验收再往下走。遇到陌生的库函数，先用 `go doc 包名.函数名` 看签名。卡住时可以只打开本课链接的那一个参考文件，找到自己缺的那一步再回来写。

## 第 0 课 · 留一块空地

从仓库根目录执行以下命令。参考实现在 `admin/services`，你手写的代码放在旁边的 `admin/services-practice`。两个目录各有自己的 `go.mod`，可以使用相同的模块名。后面的后端命令都在练习目录执行。

```sh
mkdir -p admin/services-practice/cmd/api
cd admin/services-practice
go mod init example.com/admin/services
go version
go env CGO_ENABLED
cc --version
```

确认 Go 版本至少为 1.22，后面会用到带 HTTP 方法的路由模式和路径参数。SQLite 驱动会编译 C 代码。最后两项应当分别输出 `1` 和编译器版本。下面用到的 `sqlite3` 命令仅用于手工查看数据，启动应用只需要 Go 驱动。本教程的命令适用于 macOS 的 zsh 和 Linux 的 Bash。

先画两条链路，以后每写一个文件，试着在图上指出它所在的位置。

```text
启动：cmd/api → internal/app → 打开数据库、初始化管理员、组装路由、监听端口
请求：浏览器 → /api → internal/httpapi → internal/modules → SQLite
```

把“登录后能列出用户”拆开来看：浏览器在登录成功时收到 Cookie，下一次请求列表时自动带上 Cookie。服务端需要把这一串凭据认回同一位管理员。用户记录、密码校验和登录会话各有不同的生命周期，下面分别实现。

## 第 1 课 · 先让一个请求往返

**动手。** 新建 `cmd/api/main.go`，只实现这一版临时入口。它会把端口、路由、响应类型这三个常见问题单独暴露出来。

```go
package main

import (
    "encoding/json"
    "log"
    "net/http"
)

func main() {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(map[string]string{"message": "pong"})
    })
    log.Fatal(http.ListenAndServe("127.0.0.1:8088", mux))
}
```

```sh
gofmt -w cmd/api/main.go
go run ./cmd/api
```

另开一个终端执行 `curl -i http://127.0.0.1:8088/api/ping`。验收时看三处：状态码为 200，响应头有 `application/json`，正文里有 `"pong"`。把 curl 改成 `curl -i -X POST http://127.0.0.1:8088/api/ping`，预测状态码再执行，应该看到 405。回到第一个终端按 Ctrl-C。后面把这段临时入口替换成正式启动代码。

## 第 2 课 · 建表，让数据跨过一次重启

**动手。** 把驱动和密码库的版本固定下来。Go 只会把 `internal/` 中的包提供给这个项目内的调用者，用它来容纳接下来的实现。

```sh
mkdir -p internal/platform/sqlite internal/config internal/app
mkdir -p internal/modules/users internal/modules/auth internal/httpapi
go get github.com/mattn/go-sqlite3@v1.14.22 golang.org/x/crypto@v0.32.0
```

先写 `internal/platform/sqlite/schema.sql`。动笔前问自己三个问题：两个人能不能同时注册同一个用户名？普通账号能不能成为后台管理员？管理员退出后，旧的 Cookie 怎样立即失效？

| 表 | 需要存的东西 | 由数据库守住的条件 |
| --- | --- | --- |
| users | 自增 ID、用户名、显示名、bcrypt 密码哈希、状态、管理员标记、创建时间 | 用户名大小写不敏感且唯一，状态取 active 或 disabled，初始管理员唯一 |
| sessions | 随机令牌的摘要、用户 ID、到期时间 | 摘要唯一，用户 ID 引用 users 的主键 |

把用户名列声明为 `TEXT NOT NULL COLLATE NOCASE UNIQUE`，用 `CHECK` 限制状态。可以为管理员标记建部分唯一索引，只约束标记为真的行。所有建表和建索引语句使用 `IF NOT EXISTS`。手写完先在内存库检查 SQL：

```sh
sqlite3 :memory: -cmd '.read internal/platform/sqlite/schema.sql' '.schema'
```

再写同包的 `db.go`。让一个打开数据库的函数接收路径，返回 `(*sql.DB, error)`。用 `os.MkdirAll` 创建父目录；用 `_ "github.com/mattn/go-sqlite3"` 注册驱动；通过 `//go:embed schema.sql` 把建表语句编入程序。这个函数负责打开连接、启用外键、执行 schema，在初始化失败时关闭资源。练习版可以限制为一个打开的连接，进入事务后所有查询一律经由 `tx` 发出，否则可能在等待自己占用的连接。

**验收。** 在 `db_test.go` 里用 `filepath.Join(t.TempDir(), "admin.db")` 打开数据库，两次打开之间调用 `Close()`。每次用下面的查询检查两张表都存在，再执行 `go test -v ./internal/platform/sqlite`。你现在有一条能发现 schema 拼写错误、又能验证重复启动的检查。

```sql
SELECT count(*) FROM sqlite_master
WHERE type = 'table' AND name IN ('users', 'sessions');
-- 应当得到 2
```

如果这是你写的第一个数据库测试，可以从这个最小版本起步。让测试通过后，再把打开、检查、关闭的过程重复一次，验证重复启动。

```go
package sqlite

import (
    "path/filepath"
    "testing"
)

func TestOpenCreatesTables(t *testing.T) {
    db, err := Open(filepath.Join(t.TempDir(), "admin.db"))
    if err != nil {
        t.Fatal(err)
    }
    defer db.Close()
    var n int
    err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('users','sessions')").Scan(&n)
    if err != nil || n != 2 {
        t.Fatalf("table count=%d, err=%v", n, err)
    }
}
```

对照 [SQLite 初始化](../services/internal/platform/sqlite/db.go) 和[建表语句](../services/internal/platform/sqlite/schema.sql)。

## 第 3 课 · 跑出第一个可持久化的管理员

**动手一，配置。** 在 `internal/config` 定义一个结构体，把启动地址、数据库文件、初始用户名和初始密码集中读取。把临时的 `main` 拆开，让 `cmd/api` 只调用 `internal/app` 并报告启动错误。后面每写完一层，就在 app 中多装配一个依赖。

| 环境变量 | 缺省值或用途 |
| --- | --- |
| ADMIN_ADDR | 127.0.0.1:8088 |
| ADMIN_DB | data/admin.db，相对启动工作目录 |
| ADMIN_USERNAME | admin，首次初始化用 |
| ADMIN_PASSWORD | 首次初始化必填，8–72 字节 |

**动手二，区分两种模型。** 在 `internal/modules/users` 写 `User`，导出 `ID`、`Username`、`DisplayName`、`Status` 和 `CreatedAt` 并设置相应的 JSON 标签。把密码哈希和管理员标记留在服务端。给业务服务结构体放一个 `*sql.DB` 字段，通过构造函数注入，这样测试可以换成临时数据库。

**动手三，初始化。** 在 app 打开数据库后调用初始化方法。方法先查是否已有管理员，有就成功返回。仅在第一次创建时验证用户名和密码。用户名为 3–32 位英文字母、数字、下划线、点或连字符；密码按 `len(password)` 检查字节数，中文密码的字节数与字数不同。哈希的核心只有一行：

```go
hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
```

初始化代码在事务里使用同一个 `tx` 完成「查是否已有管理员 → 写入首个管理员 → 提交」。可以让公共的插入函数接收一个只需要 `QueryRowContext` 方法的小接口。这样初始化传入 `*sql.Tx`，普通新增传入 `*sql.DB`，两条路径共用相同的校验和哈希逻辑。

生成哈希后，先处理 `err`，再用带 `?` 占位符的 INSERT 写入，状态设为 `active`，管理员标记设为真。让数据库也约束唯一性。不要在每次启动时执行更新密码的操作，否则服务重启会把管理员自己修改的密码覆盖掉。

**验收。** 此时 app 可以暂时保留上一课的 ping 路由。选择一个新的临时库，下面的示例密码专供这份临时库和后续 curl 使用。同一个后端终端保留到第 8 课。

```sh
export ADMIN_DB="$(mktemp -d)/workshop.db"
export ADMIN_USERNAME=admin
export ADMIN_PASSWORD='Practice-Admin-42'
go run ./cmd/api
```

看到监听日志后按 Ctrl-C，再运行 `sqlite3 "$ADMIN_DB" 'SELECT id, username, status FROM users;'`，应只有一行 admin。执行 `unset ADMIN_PASSWORD`，再次启动，仍应成功且没有第二个管理员。下课前按 Ctrl-C。看一眼自己写的表，解释为什么凭数据库里存储的值可以验证口令，又不必把明文放进 users 表。

对照 [config](../services/internal/config/config.go)、[启动装配](../services/internal/app/run.go) 和[用户模块](../services/internal/modules/users/service.go)。

## 第 4 课 · 登录一次，认得下一次请求

**先写业务，再碰 HTTP。** 在 `internal/modules/auth` 写三个操作：验证账号并签发会话、根据令牌查当前用户、注销一条会话。它们接收 `context.Context`，只处理普通的 Go 值；把“从 Cookie 读写字符串”留给下一课的 handler。

1. 登录时用占位符查用户，在服务端读取哈希。调用 `bcrypt.CompareHashAndPassword(hash, []byte(password))`。只有密码正确、状态为 active 且具有管理员标记的账号可以通过。不存在的用户名和错误口令对外使用相同的认证失败结果。
2. 用 `crypto/rand` 生成 32 字节，将它编码成可以放入 Cookie 的字符串。用 SHA-256 给这个字符串计算摘要，保存摘要、用户 ID 和八小时后的到期时间。把原始字符串交给 HTTP 层。这样即使同一个管理员连续登录两次，也会得到不同的凭据。
3. 查询当前用户时，用同样算法计算收到的 Cookie 的摘要，关联 sessions 和 users，同时检查到期时间、用户当前状态及管理员标记。没有有效记录时返回可由 handler 识别的认证错误。
4. 退出时按摘要删除会话。查询会话和删除会话都应在 SQL 中绑定参数。给 SQL 调用传入收到的 context，让超时或取消能沿调用链传下去。

一段可以单独写出来的核心代码是令牌生成。把下面三种值分别写在纸上：随机字节、交给浏览器的字符串、存进数据库的摘要。查询会话时，从其中哪一个可以重新算出数据库里的值？

```go
var raw [32]byte
if _, err := rand.Read(raw[:]); err != nil {
    return users.User{}, "", err
}
token := base64.RawURLEncoding.EncodeToString(raw[:])
digest := sha256.Sum256([]byte(token))
// INSERT 时绑定 digest[:]，登录成功时返回 token。
```

再想一个并发情形：校验旧密码时，另一请求刚刚修改了密码。可以用 `INSERT INTO sessions … SELECT … FROM users WHERE id = ? AND password_hash = ?` 附带验证过的哈希，同时检查状态和标记。影响行数为 0 时拒绝签发会话，从而保住“改密后旧凭据失效”这条约束。

**验收。** 新建 auth 包测试，用第 3 课的方法在临时库里创建管理员。亲手写下这组断言，然后运行 `go test -v ./internal/modules/auth`：

```text
Login(admin, 错误密码) → 认证失败，sessions 行数为 0
Login(admin, 正确密码) → 非空令牌 A；再登录一次 → 令牌 B，与 A 不同
Current(A) → 当前管理员的 ID
Logout(A) → 成功；Current(A) → 认证失败；Current(B) → 仍然成功
把 B 对应会话的到期时间改到过去，再次 Current(B) → 认证失败
```

上面是行为草图，方法名可自己取。容易混淆的地方是两种哈希各有用途：bcrypt 验证用户选择的密码，SHA-256 用于查找服务端生成的高随机性令牌。对照[认证模块](../services/internal/modules/auth/service.go)。

## 第 5 课 · 把会话接到 HTTP

**动手。** 在 `internal/httpapi` 先写登录相关的三个接口。用 Go 1.22 的方法路由注册到 `http.NewServeMux()`。在 handler 中按“读取输入 → 调用业务方法 → 写响应”的顺序写。每个错误出口写完状态码后立即 `return`，避免同一请求被写两次。

| 方法和路径 | 输入 | 成功 | 失败分支 |
| --- | --- | --- | --- |
| POST /api/auth/login | JSON 的 username、password | 200，`{"data":用户}` 和 Set-Cookie | 错误账号或口令 401 |
| GET /api/auth/me | 会话 Cookie | 200，`{"data":用户}` | 缺少或过期的会话 401 |
| POST /api/auth/logout | 会话 Cookie | 204，清除 Cookie | 旧凭据此后访问 me 得到 401 |

- 写一个 JSON 响应函数：先设 `Content-Type`，再写状态码，最后 Encode。204 直接结束。错误响应约定为 `{"error":"给用户看的原因"}`。
- 登录成功用 `http.SetCookie` 设置 `admin_session`。指定 `Path=/`、`HttpOnly`、`SameSite=Strict` 和八小时的有效期。注销时先让服务端会话失效，再用同名、同路径且 `MaxAge: -1` 的 Cookie 告知浏览器清除。
- 写鉴权包装器，读 `r.Cookie("admin_session")`，查会话，失败返回 401，成功将服务端查到的用户交给下一个 handler。下面的用户接口全部用它包装。操作人 ID 只能来自这里。
- 将读取 JSON 和业务错误到 HTTP 状态码的映射集中起来。限制请求体大小，拒绝拼错的字段。意外的数据库错误记录在服务端，给客户端返回 500 和简短的失败原因。
- 回到 app，组装已有的 db、users、auth、router，替换临时的 ping 路由。为 `http.Server` 设置超时，结束时关闭数据库。现在可独立运行登录流程。

参考实现还会拒绝浏览器标为跨站的写请求。会话 Cookie 在直接的 HTTPS 连接下带 Secure，本地 HTTP 开发通过 Umi 开发服务器的同源代理联调。

**组装检查。** 在 app 打开 db 并完成 Bootstrap 后，先创建 `auth.New(db)` 和 `users.New(db)`，然后调用 `httpapi.New(authService, userService)`，将返回值填入 `http.Server.Handler`。让 `cmd/api/main.go` 通过 `app.Run(config.Load())` 启动服务。在后续课中，每次修改 Go 代码，先在后端终端按 Ctrl-C，再运行 `go run ./cmd/api`。沿用同一个 ADMIN_DB，前一课创建的会话才能继续用。

**验收。** 用第 3 课那个临时库启动服务。另开终端，将下面的变量和命令放在**同一个**终端执行；后面几课都复用它们。curl 的 `-c` 保存服务端颁发的 Cookie，`-b` 在请求中带回它。

```sh
api=http://127.0.0.1:8088/api
jar="$(mktemp)"
curl -i "$api/auth/me"
curl -i -c "$jar" -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"Practice-Admin-42"}' "$api/auth/login"
curl -i -b "$jar" "$api/auth/me"
```

第一次请求 me 应返回 401，登录后带上 Cookie 应返回 200。登录响应应有 `Set-Cookie: admin_session=…` 和管理员的公开字段。把凭据留在这个终端，用于后续步骤。如果登录成功但 me 总是 401，分别检查 `-c/-b` 文件是否相同、两次 URL 的主机是否相同、Cookie 路径是否覆盖 `/api/auth/me`。

对照 [HTTP 路由和鉴权](../services/internal/httpapi/router.go) 和[认证接口](../services/internal/httpapi/auth.go)。

## 第 6 课 · 先做一条用户记录，再做一页

**动手一，新增。** 给 users 服务加 `Create(ctx, input)`。输入只有 username、displayName、password、status。显示名先 `strings.TrimSpace`，再用 `utf8.RuneCountInString` 检查 1–64 个字符。复用第 3 课的用户名和密码校验。普通账号的管理员标记在服务端设为假。INSERT 成功后取回公开字段，遇到唯一约束冲突则返回可识别的业务错误，由 handler 映射到 409。这样两个同时提交的同名请求也只会成功一次。

**动手二，列表。** 给服务加 `List(ctx, q, status, page, pageSize)`。在 handler 把 URL 参数转成整数，省略时使用 1 和 10。在业务层校验页码为 1–1,000,000、每页为 1–100、状态合法。用同一个过滤条件查询 `COUNT(*)` 和当页记录。两个查询放在一个事务里，以便 `total` 和这一页的 items 对应同一份数据。

可以先在 sqlite3 里把 `?` 替换成字面值跑通 SELECT，再回到 Go 用参数绑定。参考实现的查询骨架如下：

```sql
SELECT id, username, display_name, status, created_at
FROM users
WHERE (? = '' OR status = ?)
  AND (instr(lower(username), lower(?)) > 0 OR instr(lower(display_name), lower(?)) > 0)
ORDER BY id DESC LIMIT ? OFFSET ?;
```

参数依次为 `status, status, q, q, pageSize, (page-1)*pageSize`。空搜索词能匹配所有名字。遍历 `rows.Next()` 后检查 `rows.Err()`。将结果初始化为非 nil 的空切片，这样没命中时前端仍能收到 `[]`。

**接入路由。** `POST /api/users` 成功返回 201 和 `{"data":用户}`，`GET /api/users` 返回 200 和 `{"data":{"items":[...],"total":记录数}}`。先执行一遍不带 Cookie 的请求，应当得到 401；再用第 5 课的 jar 验证业务流程。

```sh
create='{"username":"lin.demo","displayName":"小林","password":"Member-pass-42","status":"active"}'
curl -i -b "$jar" -H 'Content-Type: application/json' -d "$create" "$api/users"
curl -i -b "$jar" -H 'Content-Type: application/json' -d "$create" "$api/users"
curl -sS -b "$jar" "$api/users?q=lin.demo&status=active&page=1&pageSize=1"
curl -sS -b "$jar" "$api/users?q=lin.demo&status=active&page=2&pageSize=1"
```

两次新增依次返回 201 和 409。列表第一页有一项，第二页为空，两页 total 都为 1。抄下返回的这名用户的 `id`。给查询换上 `pageSize=0`，应得到 400。再把状态改成 disabled 查询，total 应变为 0。

对照 [users 服务](../services/internal/modules/users/service.go) 和[用户 HTTP 接口](../services/internal/httpapi/users.go)。

## 第 7 课 · 编辑、停用和删除

**动手。** 给 users 模块增加更新和删除方法。路由为 `PATCH /api/users/{id}` 和 `DELETE /api/users/{id}`。在 handler 里用 `r.PathValue("id")` 取正整数；把认证包装器提供的操作人 ID 和路径中的目标 ID 分别传给业务层。

给 PATCH 的输入使用指针字段。下面两次请求只差一个字段，预期行为完全不同：

```json
{"displayName":"小林同学"}
```

```json
{"displayName":"小林同学","password":""}
```

第一条应当保留旧密码，第二条应当报 400。把 `Password` 声明为 `*string` 后，缺省字段是 nil，提交空字符串会得到非 nil 指针。对 displayName 和 status 采用相同的处理。校验后只更新收到的字段，空对象也应返回 400。用户名作为稳定的登录标识，编辑表单只展示它。

1. 先写保护条件。操作人和目标是同一人时，禁用或删除返回 409。
2. 更新密码时先生成新哈希。在一个事务中更新用户并删除该用户的会话；禁用也清理会话。任一步失败就回滚。修改显示名可以保留会话。
3. 查询或更新不存在的目标，把 `sql.ErrNoRows` 转成“用户不存在”。DELETE 则检查 `RowsAffected()`，为零时返回 404。成功更新返回 200 和更新后的公开字段，成功删除返回 204。
4. 保持状态切换可逆。把 `status` 从 disabled 改回 active 走同一个 PATCH；删除使用单独的 DELETE 操作。

**验收。** 把刚才抄下的用户 ID 输入终端，不要选管理员。写操作的 curl 都带 `-i`，可以验证空响应体对应的状态码。执行 read 后输入刚才的 id 并按回车。

```sh
read -r id
curl -i -X PATCH -b "$jar" -H 'Content-Type: application/json' \
  -d '{"displayName":"小林同学","status":"disabled"}' "$api/users/$id"
curl -sS -b "$jar" "$api/users?q=lin.demo&status=disabled"
curl -i -X PATCH -b "$jar" -H 'Content-Type: application/json' \
  -d '{"status":"active"}' "$api/users/$id"
curl -i -X DELETE -b "$jar" "$api/users/$id"
curl -i -X DELETE -b "$jar" "$api/users/$id"
```

两次删除依次返回 204 和 404。最后用管理员自己的 ID 尝试停用，验证 409；只修改管理员的显示名，验证原 Cookie 继续可用。用临时库给管理员修改密码后，带旧 Cookie 访问 me 应返回 401，用新密码重新登录才能继续。

## 第 8 课 · 固定回归测试，再接上页面

先选一个值得长期保留的断言：没有 Cookie 时，即使知道用户列表的 URL 也读取不到数据。下面这段代码可以写进 `internal/httpapi/router_test.go`；它使用参考版的构造函数名。如果自己给函数起了别的名字，在这里对应调整。

```go
package httpapi_test

import (
    "net/http"
    "net/http/httptest"
    "path/filepath"
    "testing"

    "example.com/admin/services/internal/httpapi"
    "example.com/admin/services/internal/modules/auth"
    "example.com/admin/services/internal/modules/users"
    "example.com/admin/services/internal/platform/sqlite"
)

func TestUsersRequiresLogin(t *testing.T) {
    db, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
    if err != nil {
        t.Fatal(err)
    }
    t.Cleanup(func() { db.Close() })
    router := httpapi.New(auth.New(db), users.New(db))
    req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
    rec := httptest.NewRecorder()
    router.ServeHTTP(rec, req)
    if rec.Code != http.StatusUnauthorized {
        t.Fatalf("GET /api/users: got %d, want 401; body=%s", rec.Code, rec.Body)
    }
}
```

继续扩展这份测试：初始化管理员，发登录请求，在 recorder 的 `Result().Cookies()` 里取出 Cookie；给下一次请求调用 `req.AddCookie(cookie)`。覆盖一次创建、一次重名和一次退出，再用旧 Cookie 请求 me。这样即使跳过前端，也能区分是路由、权限还是数据库的行为发生了变化。测试数据库始终放在 `t.TempDir()`。

```sh
go fmt ./...
go mod tidy
go test -v ./...
go vet ./...
```

写完自己的断言，还可以对照参考版的[接口与会话回归测试](../services/internal/httpapi/router_test.go)，找一条自己漏掉的分支补上。

**和真实前端联调。** 保持练习版服务运行。从仓库根目录另开一个终端执行：

```sh
cd admin/web
corepack pnpm install --frozen-lockfile
corepack pnpm dev
```

打开 [本地后台](http://127.0.0.1:5173)。使用临时库里当前有效的管理员密码。依次走一遍「登录 → 新增用户 → 搜索 → 编辑 → 刷新 → 删除 → 退出」。在浏览器网络面板中找出下面三次往返：

| 页面操作 | 应观察到的请求 | 成功标志 |
| --- | --- | --- |
| 登录 | POST /api/auth/login | 200 和 Set-Cookie |
| 刷新用户管理 | GET /api/auth/me，随后 GET /api/users | 前一条恢复身份，后一条返回 items 和 total |
| 退出后刷新 | POST /api/auth/logout，再 GET /api/auth/me | 204，刷新时 401，页面显示登录表单 |

最后保留一名普通用户，重启后端再查列表，验证同一数据库中的用户仍在。带正确密码的普通用户登录后台也应收到 401。你现在既能解释请求走过哪些层，也有一组能在修改实现后重跑的验收方法。

### 根据现象定位

| 现象 | 下一步看哪里 |
| --- | --- |
| 启动提示首次设置密码 | 确认 ADMIN_DB 指向之前的文件，或为空库设置一个 8–72 字节的 ADMIN_PASSWORD |
| go-sqlite3 报需要 CGO | 运行 `go env CGO_ENABLED` 和 `cc --version`，装好 C 工具链并启用 CGO 后再运行 |
| 端口被占用 | 例如用 `ADMIN_ADDR=127.0.0.1:18088 go run ./cmd/api` 启动后端，前端用 `API_TARGET=http://127.0.0.1:18088 corepack pnpm dev`；curl 的 api 变量也需同步 |
| curl 成功，网页报无法连接 | 在浏览器网络面板看 /api 请求，确认 Umi 开发代理的目标端口上运行的是这套后端 |
| 登录返回 415 | 查看请求头是否为 application/json；curl 的 -d 单独使用会发送表单类型 |
| 搜索无结果后页面报错 | 查看响应体是否为 `{"data":{"items":[],"total":0}}`，检查空切片及字段名 |
| 事务中的第二次查询一直不返回 | 检查事务内是否误用了 db 而非 tx，确保 rows 关闭并处理迭代错误 |
