# 后台管理练习

技术栈为 **Go、Gin、GORM、MySQL、Redis**，前端用 React 和 Umi 4。管理员可以登录、退出、搜索、新增、编辑、停用和删除用户。普通用户的数据保存在 MySQL，登录后台的权限属于初始管理员。每次登录签发一个 Redis 会话，有效期为 8 小时。

**想自己写后端，从[手写 services 教程](docs/services-workshop.md)第 0 课开始。** `services-practice/` 是你的练习目录，`services/` 是完整参考实现。下面的快速启动会运行参考版。两者可以使用同一个前端。

## 启动参考版

需要 Go 1.25+、带 Compose v2 的 Docker，以及 Node.js 20.19+（20.x）或 22.12+。前端依赖锁定在 pnpm 9.15.0。也可以使用已有的 MySQL 和 Redis，连接方式见下文。

**终端一，启动数据库和后端。** 从仓库根目录运行：

```sh
cd admin
docker compose up -d --wait
docker compose ps
cd services
export ADMIN_MYSQL_DSN='workshop:workshop-local-pass@tcp(127.0.0.1:13306)/admin_workshop?charset=utf8mb4&parseTime=true&loc=UTC'
export ADMIN_REDIS_ADDR='127.0.0.1:16379'
read -rs ADMIN_PASSWORD
export ADMIN_PASSWORD
go run ./cmd/api
```

执行 `read` 后输入自己设置的后台管理员密码（8–72 字节），按回车。默认管理员用户名是 `admin`。已有管理员时可省略 `ADMIN_PASSWORD`，重启不会改写密码。MySQL 使用独立的数据卷，首次启动自动执行[用户表迁移](services/migrations/001_users.sql)。Redis 使用 AOF 和自己的数据卷。服务默认监听 `127.0.0.1:8088`。

**终端二，启动页面。** 从仓库根目录运行：

```sh
cd admin/web
corepack pnpm install --frozen-lockfile
corepack pnpm dev
```

打开[本地后台](http://127.0.0.1:5173)，用刚设置的管理员账号登录。Umi 把 `/api` 请求转给 Go 服务。练习结束可从 `admin/` 执行 `docker compose stop`。这里的 MySQL 示例口令仅用于 Compose 本机练习环境。

## 连接已有 MySQL 和 Redis

准备一个独立的 MySQL 8.4 数据库，字符集为 `utf8mb4`。使用有建表权限的账号在目标库执行一次迁移，例如在 `admin/services` 运行：

```sh
mysql -h 127.0.0.1 -P 3306 -u workshop -p admin_workshop < migrations/001_users.sql
```

运行期的 MySQL 账号需对 users 表拥有 SELECT、INSERT、UPDATE、DELETE 权限。设置下面的变量再运行 `go run ./cmd/api`。Go 服务只连接你指定的库。若有旧版 `.db` 文件，切换后需在 MySQL 初始化管理员；旧文件中的用户不会自动导入。

| 环境变量 | 用途 |
| --- | --- |
| ADMIN_MYSQL_DSN | 必填，格式为 `用户:密码@tcp(主机:端口)/库名?charset=utf8mb4&parseTime=true&loc=UTC` |
| ADMIN_REDIS_ADDR | Redis 地址，缺省为 127.0.0.1:6379。使用本项目 Compose 时指定 127.0.0.1:16379 |
| ADMIN_REDIS_PASSWORD | Redis 连接密码，按实例配置填写 |
| ADMIN_REDIS_PREFIX | Redis 会话键前缀，默认 admin。不同环境共用 Redis 时取不同值 |
| ADMIN_ADDR | Go 服务地址，默认 127.0.0.1:8088 |
| ADMIN_USERNAME、ADMIN_PASSWORD | 首次初始化使用的后台管理员凭据 |

## 和智剪的架构对应

| 职责 | 智剪 | 本项目 |
| --- | --- | --- |
| Umi 页面、路由和开发代理 | web/config、web/src | [路由](web/config/routes.ts)、[代理](web/config/config.ts)、[页面](web/src/pages) |
| 启动与资源装配 | service/cmd/api、internal/app、internal/httpapi/application.go | [入口](services/cmd/api/main.go)、[装配 MySQL 和 Redis](services/internal/app/run.go) |
| Gin 路由与业务模块 | service/internal/httpapi、internal/modules | [路由](services/internal/httpapi/router.go)、[用户](services/internal/modules/users/service.go)、[认证](services/internal/modules/auth/service.go) |
| 存储驱动和建表版本 | service/internal/platform、service/migrations | [MySQL 连接池](services/internal/platform/mysql/db.go)、[Redis 客户端](services/internal/platform/rediscache/client.go)、[SQL 迁移](services/migrations) |

## 运行测试

启动上面的 Compose 依赖后，从仓库根目录执行以下命令验证真实存储行为。测试使用独立的建库账号，新建随机命名的数据库和 Redis 键前缀，结束时清理本次数据。

```sh
cd admin/services
export ADMIN_TEST_MYSQL_DSN='root:workshop-local-root@tcp(127.0.0.1:13306)/'
export ADMIN_TEST_REDIS_ADDR='127.0.0.1:16379'
go test -v -count=1 ./...
go vet ./...
```

测试检查权限、大小写重名、筛选分页、重连后的持久化、Redis TTL、退出及改密后的会话失效。未设置两个测试地址时，真实存储用例会显示 SKIP。前端在 `admin/web` 执行 `corepack pnpm typecheck` 和 `corepack pnpm build`。
