# 开发与构建

## 环境

| 工具 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.26.3 | 后端 |
| Node.js | ^20.19.0 或 >=22.12.0 | 前端 |
| pnpm | 见 `frontend/package.json` 的 `packageManager` | 前端 |
| protoc | — | 改了 proto 之后生成代码 |
| make | — | 用 Makefile 时 |

## 目录

```text
api/proto/v1/        接口定义（proto），每个模块一个文件
api/proto/momoko/    接口鉴权声明 (momoko.access)
api/gen/             proto 生成的 Go 代码（不要手改）
cmd/momoko/          程序入口、命令行（install / start / stop …）、依赖注入
configs/             配置文件 config.yaml
internal/service/    接口层：把请求交给 biz
internal/biz/        业务逻辑
internal/data/       数据库读写；ent schema 在 data/ent/schema
internal/server/     HTTP、gRPC、通行证 server 的组装
internal/initialize/ 初始化向导
pkg/                 与业务无关的底层能力（鉴权中间件、签名、协议客户端、文件、进程……）
frontend/src/        管理后台前端
frontend/passport/   用户通行证（玩家端）前端
frontend/public/games/ 游戏图片素材
design/              界面设计稿与游戏接入协议
```

每个模块在 `service`、`biz`、`data` 各一个文件。代码规范见 [AGENTS.md](../AGENTS.md)。

## 本地运行

后端：

```bash
go run -tags dev ./cmd/momoko -conf ./configs
```

`-tags dev` 不嵌入前端产物，不用先构建前端。首次运行打开 `http://localhost:22633` 走初始化向导。

前端（另开一个终端）：

```bash
cd frontend
pnpm install
pnpm dev
```

| 地址 | 内容 | 单独启动 |
| --- | --- | --- |
| http://localhost:3007 | 管理后台 | `pnpm dev:admin` |
| http://localhost:3008 | 用户通行证 | `pnpm dev:passport` |

前端连的后端地址在 `frontend/.env.development`（`VITE_API_BASE_URL`、`VITE_PASSPORT_API_BASE_URL`）。

设置环境变量 `DEPLOY_ENV=dev` 会打印 SQL 日志。

## 构建

```bash
cd frontend && pnpm install && pnpm build && cd ..
go build -trimpath -ldflags "-X main.Name=momoko -X main.Version=dev" -o ./bin/momoko ./cmd/momoko
```

`pnpm build` 产出三样：

| 目录 | 内容 | 去向 |
| --- | --- | --- |
| `frontend/dist` | 管理后台 | 嵌进程序 |
| `frontend/dist-passport` | 用户通行证 | 嵌进程序 |
| `frontend/dist-games` | 游戏图片素材 | 不嵌进程序，单独上传 |

游戏素材：把 `dist-games` 里的内容（每个游戏一个目录）传到对象存储或 CDN，允许公开读，再到 系统设置 → 储存 → 游戏素材地址 填这个目录的地址。不填时界面显示占位图。发布版本附带 `momoko_<版本>_games.zip`。

发布由 `.github/workflows/build.yml` 完成：构建前端，再为 Windows、Linux、macOS、NetBSD 的各架构编译，打包成 `momoko_<版本>_<系统>-<架构>.zip / .tar.gz`。

## 生成代码

| 命令 | 作用 |
| --- | --- |
| `make init` | 安装 protoc 插件、kratos、wire |
| `make api` | 由 `api/proto` 生成 Go 代码、HTTP / gRPC 代码、OpenAPI，以及前端类型 `frontend/src/types/v1` |
| `make config` | 由 `internal/conf/conf.proto` 生成配置结构 |
| `go generate ./internal/data/ent` | 由 ent schema 生成数据库代码 |
| `make gen` | `go generate ./...`、`go mod tidy`、构建前端 |
| `make all` | 以上全部 |
| `make test` | Go 测试、前端 ESLint、前端构建 |

## 加一个接口

1. 在 `api/proto/v1/<模块>.proto` 加 rpc，写上 HTTP 路由和鉴权声明：

   ```proto
   rpc ListFoo(ListFooRequest) returns (ListFooResponse) {
     option (momoko.access) = {permission: "foo:view"};
     option (google.api.http) = { get: "/api/v1/foo" };
   }
   ```

   鉴权写法见[用户与权限](access.md#接口鉴权)。没写鉴权声明的接口，程序启动时直接报错。
2. `make api`。
3. 在 `internal/service/<模块>.go` 实现，业务放 `biz`，数据库放 `data`。
4. 新服务要在 `internal/server/http.go`（管理端）或 `internal/server/passport.go`（通行证）注册，两边不混用。

WebSocket、文件下载这类不走 proto 的路由，由服务的 `Routes()` 返回，同样每条写明鉴权。

## 改数据库

- 改 `internal/data/ent/schema` 后执行 `go generate ./internal/data/ent`。启动时自动迁移：建表、加列，schema 里删掉的列和索引也会从库里删掉，列里的数据跟着没了。
- 要保留或转换数据的改动（改数据、把旧列的数据搬到新列）写 SQL 脚本放 `internal/data/migration/sql`，文件名 `<序号>_<名称>.sql`。启动时按序号执行还没执行过的脚本，记在 `sql_migrations` 表。语句用分号分隔，标识符用双引号（MySQL 下自动换成反引号）。

## 配置文件

`configs/config.yaml`：

```yaml
server:
  http:
    addr: 0.0.0.0:22633        # 管理后台
    timeout: 15s
  grpc:
    addr: 0.0.0.0:22733        # 给主控接入本机
    timeout: 15s
    # tls_cert_file: ./configs/grpc.crt
    # tls_key_file: ./configs/grpc.key
passport:
  enabled: true                # 用户通行证
  addr: 0.0.0.0:22634
  timeout: 15s
data:
  database:
    driver: sqlite3            # sqlite3 / mysql / postgres
    source: file:./data/momoko.db?_pragma=foreign_keys(1)
auth:
  secret: <随机字符串>         # 令牌签名与敏感数据加密的主密钥
```

- `auth.secret` 为空或太弱时程序拒绝启动；初始化向导会生成一个。换掉它，所有登录失效，加密保存的密钥也解不开。
- `server.http.trusted_proxies`：信任哪些反向代理传来的客户端 IP（IP 或 CIDR 列表）。不写时信任本机和内网地址；写 `["none"]` 一个都不信。
