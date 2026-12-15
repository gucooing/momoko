# 开发与构建

开发中的常用操作（装工具、下依赖、生成代码、升级依赖、运行、检查）都用 `make`，`make help` 列出全部目标。

## 环境

| 工具 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.27.5（`go.mod`） | 后端 |
| Node.js | ^20.19.0 或 >=22.12.0 | 前端 |
| pnpm | 见 `frontend/package.json` 的 `packageManager` | 前端 |
| make、curl | — | `make` 目标；Linux / macOS 还要 `unzip`，Windows 在 Git Bash 里运行 make |

代码生成用的工具不用自己装，`make init` 把它们装进仓库里的 `.tools`（不进 git）：

| 工具 | 版本由谁决定 |
| --- | --- |
| protoc | `Makefile` 的 `PROTOC_VERSION` |
| protoc-gen-go、protoc-gen-go-grpc、protoc-gen-go-http、protoc-gen-openapi | `go.mod` 的 `tool` 指令 |
| ent、wire | `go.mod` 的 `tool` 指令（经 `go generate` 运行） |
| ts-proto | `frontend/package.json` 的开发依赖 |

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

## Make 目标

| 目标 | 作用 |
| --- | --- |
| `make init` | 新机器第一步：`make tools` 加 `make deps` |
| `make tools` | 把 protoc 和 Go 的 protoc 插件装进 `.tools`；`go.mod` 变了会重装插件 |
| `make deps` | 下载 Go 模块，安装前端依赖（`pnpm install --frozen-lockfile`） |
| `make generate` | 生成全部代码：`api`、`config`、`ent`、`wire` |
| `make api` | 由 `api/proto` 生成 Go 代码、HTTP / gRPC 代码、OpenAPI 和前端类型 `frontend/src/types` |
| `make config` | 由 `internal/conf/conf.proto` 生成配置结构 |
| `make ent` | 由 `internal/data/ent/schema` 生成数据库代码 |
| `make wire` | 生成 `cmd/momoko` 的依赖注入 |
| `make upgrade` | 把 Go 依赖和代码生成工具升到最新，再生成全部代码 |
| `make run` | 以开发模式运行后端 |
| `make frontend` | 构建管理后台和通行证前端 |
| `make build` | 编译到 `./bin`（先 `make frontend`） |
| `make test` | 与 CI 相同的检查：前端 ESLint 与构建、gofmt、go vet、go test |

proto 文件按路径排序后交给 protoc，同一份 proto 在任何机器上生成的代码都一样。生成的代码随源码一起提交。

## 本地运行

```bash
make init
make run
```

`make run` 即 `go run -tags dev ./cmd/momoko -conf ./configs`：`-tags dev` 不嵌入前端产物，不用先构建前端。首次运行打开 `http://localhost:22633` 走初始化向导；通行证端口 22634 在初始化完成后才启动。

前端（另开一个终端）：

```bash
cd frontend
pnpm dev
```

| 地址 | 内容 | 单独启动 |
| --- | --- | --- |
| http://localhost:3007 | 管理后台 | `pnpm dev:admin` |
| http://localhost:3008 | 用户通行证 | `pnpm dev:passport` |

前端连的后端地址在 `frontend/.env.development`（`VITE_API_BASE_URL`、`VITE_PASSPORT_API_BASE_URL`）。

设置环境变量 `DEPLOY_ENV=dev` 会打印 SQL 日志。

不带 `-tags dev` 的 `go build`、`go vet`、`go test` 要嵌入前端产物，需要先 `make frontend`；只看后端时加 `-tags dev`。

`pkg/claudesdk`（Go 写的官方 Claude Agent SDK 会话函数）有一组和官方 SDK 对照的测试：本机装一份 `@anthropic-ai/claude-agent-sdk`、有 Node 时，把环境变量 `CLAUDE_AGENT_SDK_DIR` 设成它的目录再跑 `go test ./pkg/claudesdk/ -run Official -v`，会拿本机所有 Claude Code 会话（先复制一份，删除只在复制的上做）和测试用例逐个比对两边的结果。Claude Code 或官方 SDK 升级后跑一遍，看结果还对不对得上。没设时这组测试跳过。

## 构建

```bash
make frontend
make build
```

`make frontend`（`pnpm build`）产出三样：

| 目录 | 内容 | 去向 |
| --- | --- | --- |
| `frontend/dist` | 管理后台 | 嵌进程序 |
| `frontend/dist-passport` | 用户通行证 | 嵌进程序 |
| `frontend/dist-games` | 游戏图片素材 | 不嵌进程序，单独上传 |

游戏素材：把 `dist-games` 里的内容（每个游戏一个目录）传到对象存储或 CDN，允许公开读，再到 系统设置 → 储存 → 游戏素材地址 填这个目录的地址。不填时界面显示占位图。发布版本附带 `momoko_<版本>_games.zip`。

发布由 `.github/workflows/build.yml` 完成：构建前端，再为 Windows、Linux、macOS、NetBSD 的各架构编译，打包成 `momoko_<版本>_<系统>-<架构>.zip / .tar.gz`。

## 升级依赖

`make upgrade` 执行 `go get -u ./... tool` 和 `go mod tidy`，把 Go 依赖和代码生成插件（含 ent、wire）一起升到最新，再 `make generate`。protoc 改 `Makefile` 的 `PROTOC_VERSION`，ts-proto 在 `frontend` 里 `pnpm add -D ts-proto@latest`，改完 `make generate`。Go 版本改 `go.mod` 的 `go` 行，同时改 `.github/workflows` 里的 `GO_VERSION`。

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
4. 新服务要在 `internal/server/http.go`（管理端）或 `internal/server/passport.go`（通行证）注册，两边不混用；改了依赖注入后 `make wire`。

WebSocket、文件下载这类不走 proto 的路由，由服务的 `Routes()` 返回，同样每条写明鉴权。

## 改数据库

- 改 `internal/data/ent/schema` 后执行 `make ent`。启动时自动迁移：建表、加列，schema 里删掉的列和索引也会从库里删掉，列里的数据跟着没了。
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
