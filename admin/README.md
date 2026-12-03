# 后台管理练习

一个由 Go 服务和 React 前端组成的小后台，只有登录和用户管理两个模块。首次启动时创建管理员。管理员可以登录、退出、搜索用户、按状态筛选、新增、编辑、启用、停用和删除用户。列表中创建的是受管理的普通账号，后台登录权限属于初始管理员。

**想自己写后端？** 从 [手写 services：从空目录到前后端联调](docs/services-workshop.md) 的第 0 课开始。`services/` 是可以随时对照的完整实现，`web/` 可以直接连到你写的服务。

## 先跑一遍

从仓库根目录打开两个终端。需要 Go 1.22 或更高版本、支持 CGO 的 C 编译器，以及 Node.js 20.19+（20.x）或 22.12+。前端按 pnpm 9.15.0 锁定依赖。SQLite 由 Go 驱动嵌入进程。首次安装前后端依赖时需要可用的 Go 模块代理和 npm 仓库。

**终端一 · 后端**

执行 `read` 后输入你设置的管理员密码（8–72 字节），按回车。输入时终端会隐藏密码。

```sh
cd admin/services
read -rs ADMIN_PASSWORD
export ADMIN_PASSWORD
go run ./cmd/api
```

后台默认监听 `127.0.0.1:8088`。首次启动的账号为 `admin`，数据库保存在当前目录的 `data/admin.db`。已有数据库时直接运行 `go run ./cmd/api` 即可。修改已有管理员的密码请使用用户管理页，设置启动变量仅用于初始化。

**终端二 · 前端**

以下命令通过 Corepack 使用项目声明的 pnpm 版本。若已安装 pnpm 9.15.0，也可以直接运行 `pnpm`。

```sh
cd admin/web
corepack pnpm install --frozen-lockfile
corepack pnpm dev
```

打开 [本地后台](http://127.0.0.1:5173)，用刚设置的账号和密码登录。Umi 管理 `/login` 和 `/users` 两条页面路由，并把同源的 `/api` 请求转发到 `127.0.0.1:8088`。刷新页面会从服务端恢复登录状态。

## 结构和参考项目的对应关系

| 关注点 | smart.clip 中的位置 | 本项目的位置 |
| --- | --- | --- |
| Umi 配置、路由和开发代理 | `web/config/config.ts`、`web/config/routes.ts` | [Umi 配置](web/config/config.ts)、[页面路由](web/config/routes.ts) |
| 页面、布局、按业务组织的客户端请求、共享 HTTP 逻辑 | `web/src/pages`、`layouts`、`services`、`utils/http.ts` | `web/src/` 下相应目录 |
| 可执行程序和依赖组装 | `service/cmd/api`、`service/internal/app` | `services/cmd/api`、`services/internal/app` |
| 路由、业务规则、基础设施 | `service/internal/httpapi`、`modules`、`platform` | `services/internal/` 下相应目录 |

参考项目的后端目录名是 `service`，这里按练习约定取名 `services`。前端使用 React、TypeScript 和 Umi 4，Go 服务使用标准库路由和 SQLite。练习重点是一条请求如何从页面一路走到持久化，以及各层应该负责哪部分代码。

## 验证

从仓库根目录执行，两条命令分别验证后端和前端。

```sh
(cd admin/services && go test ./...)
(cd admin/web && corepack pnpm typecheck && corepack pnpm build)
```

手工验收可以按这个顺序走一遍：登录 → 新建用户 → 搜索该用户 → 修改显示名或停用 → 刷新并确认修改已保存 → 删除练习用户 → 退出。服务端的错误分支、会话失效和逐接口的 curl 验收见[手写教程](docs/services-workshop.md)。
