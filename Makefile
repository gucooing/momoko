# Momoko 的开发入口：装工具、下依赖、生成代码、升级依赖、运行、检查，make help 列出全部目标。
#
# Linux、macOS、Windows 通用。Windows 上用 GNU make，在 Git Bash 或 cmd 里运行都可以：
# 这里的命令只用 go、curl、pnpm、powershell（仅 Windows）和 unzip（仅 Linux / macOS），
# 路径用双引号，不用 find、rm、mkdir、touch、awk 这类只有 sh 才有的命令。

GOHOSTOS := $(shell go env GOHOSTOS)
GOHOSTARCH := $(shell go env GOHOSTARCH)
GOEXE := $(shell go env GOEXE)
VERSION = $(shell git describe --tags --always)

# 代码生成用的工具装在仓库里的 .tools（不进 git），不依赖 PATH 里装了什么：
#   protoc    版本是下面的 PROTOC_VERSION
#   Go 插件   protoc-gen-go、protoc-gen-go-grpc、protoc-gen-go-http、protoc-gen-openapi，版本由 go.mod 的 tool 指令决定
#   ent、wire 版本也由 go.mod 的 tool 指令决定，经 go generate 运行，不装进 .tools
#   ts-proto  版本由 frontend/package.json 决定，用 frontend/node_modules 里的那份
PROTOC_VERSION := 37.0
PROTOC_DIR := .tools/protoc-$(PROTOC_VERSION)
PROTOC_ZIP := .tools/protoc-$(PROTOC_VERSION).zip
PROTOC := $(PROTOC_DIR)/bin/protoc$(GOEXE)
GO_TOOLS := .tools/bin
TS_PROTO_PACKAGE := frontend/node_modules/ts-proto/package.json

ifeq ($(GOHOSTOS),windows)
PROTOC_ASSET := win64
UNZIP_PROTOC := powershell -NoProfile -Command "Expand-Archive -Force -Path '$(PROTOC_ZIP)' -DestinationPath '$(PROTOC_DIR)'"
TS_PROTO_PLUGIN := .\frontend\node_modules\.bin\protoc-gen-ts_proto.cmd
else
PROTOC_ASSET := $(if $(filter darwin,$(GOHOSTOS)),osx,linux)-$(if $(filter arm64,$(GOHOSTARCH)),aarch_64,x86_64)
UNZIP_PROTOC := unzip -qo "$(PROTOC_ZIP)" -d "$(PROTOC_DIR)"
TS_PROTO_PLUGIN := ./frontend/node_modules/.bin/protoc-gen-ts_proto
endif
PROTOC_URL := https://github.com/protocolbuffers/protobuf/releases/download/v$(PROTOC_VERSION)/protoc-$(PROTOC_VERSION)-$(PROTOC_ASSET).zip

PROTOC_PLUGINS := "--plugin=protoc-gen-go=$(GO_TOOLS)/protoc-gen-go$(GOEXE)" \
	"--plugin=protoc-gen-go-grpc=$(GO_TOOLS)/protoc-gen-go-grpc$(GOEXE)" \
	"--plugin=protoc-gen-go-http=$(GO_TOOLS)/protoc-gen-go-http$(GOEXE)" \
	"--plugin=protoc-gen-openapi=$(GO_TOOLS)/protoc-gen-openapi$(GOEXE)" \
	"--plugin=protoc-gen-ts_proto=$(TS_PROTO_PLUGIN)"

# proto 文件按路径排序后交给 protoc：生成结果（HTTP 处理函数的编号、OpenAPI 里同一路径归哪个服务）取决于文件顺序，
# 排序后同一份 proto 在任何机器上生成的代码都一样。
rwildcard = $(foreach d,$(wildcard $(1:=/*)),$(call rwildcard,$d,$2) $(filter $(subst *,%,$2),$d))
ACCESS_PROTO_FILES := $(sort $(call rwildcard,api/proto/momoko,*.proto))
API_PROTO_FILES := $(sort $(call rwildcard,api/proto/v1,*.proto))
INTERNAL_PROTO_FILES := $(sort $(call rwildcard,internal,*.proto))

TS_PROTO_OPTIONS := paths=source_relative,outputServices=none,outputClientImpl=false,outputEncodeMethods=false,outputJsonMethods=false,stringEnums=true,outputPartialMethods=false

GO_SOURCES := api cmd internal pkg $(wildcard *.go)
GOFMT_FILES = $(shell gofmt -l $(GO_SOURCES))

.DEFAULT_GOAL := help

.PHONY: help
help:
	$(info make init       新机器第一步：装代码生成工具（tools）并下载依赖（deps）)
	$(info make tools      把 protoc 和 Go 的 protoc 插件装进 .tools)
	$(info make deps       下载 Go 模块，安装前端依赖)
	$(info make generate   生成全部代码：api、config、ent、wire)
	$(info make api        由 api/proto 生成 Go、HTTP、gRPC、OpenAPI 代码和前端类型)
	$(info make config     由 internal/conf/conf.proto 生成配置结构)
	$(info make ent        由 internal/data/ent/schema 生成数据库代码)
	$(info make wire       生成 cmd/momoko 的依赖注入)
	$(info make upgrade    把 Go 依赖和代码生成工具升到最新，再生成全部代码)
	$(info make run        以开发模式运行后端（不嵌入前端，界面用 frontend 里的 pnpm dev）)
	$(info make frontend   构建管理后台和通行证前端)
	$(info make build      编译到 ./bin（先 make frontend）)
	$(info make test       与 CI 相同的检查：gofmt、前端 ESLint 与构建、go vet、go test)
	@go version

.PHONY: init
init: tools deps

.PHONY: tools
tools: $(PROTOC) go-tools

$(PROTOC):
	curl -fsSL --create-dirs -o "$(PROTOC_ZIP)" "$(PROTOC_URL)"
	$(UNZIP_PROTOC)

# go install 只在 go.mod 里的版本变了时才重新编译，每次都执行即可
.PHONY: go-tools
go-tools: export GOBIN := $(CURDIR)/$(GO_TOOLS)
go-tools:
	go install tool

.PHONY: deps
deps:
	go mod download
	cd frontend && pnpm install --frozen-lockfile

$(TS_PROTO_PACKAGE):
	cd frontend && pnpm install --frozen-lockfile

.PHONY: generate
generate: api config ent wire

.PHONY: api
api: tools $(TS_PROTO_PACKAGE)
	"$(PROTOC)" --proto_path=api/proto --proto_path=third_party $(PROTOC_PLUGINS) \
		--go_out=paths=source_relative:api/gen \
		$(ACCESS_PROTO_FILES)
	"$(PROTOC)" --proto_path=api/proto --proto_path=third_party $(PROTOC_PLUGINS) \
		--go_out=paths=source_relative:api/gen \
		--go-http_out=paths=source_relative:api/gen \
		--go-grpc_out=paths=source_relative:api/gen \
		--openapi_out=fq_schema_naming=true,default_response=false:frontend/src/types \
		--ts_proto_out=$(TS_PROTO_OPTIONS):frontend/src/types \
		$(API_PROTO_FILES)

.PHONY: config
config: tools
	"$(PROTOC)" --proto_path=internal --proto_path=third_party $(PROTOC_PLUGINS) \
		--go_out=paths=source_relative:internal \
		$(INTERNAL_PROTO_FILES)

.PHONY: ent
ent:
	go generate ./internal/data/ent

.PHONY: wire
wire:
	go generate ./cmd/momoko

.PHONY: upgrade
upgrade:
	go get -u ./... tool
	go mod tidy
	$(MAKE) generate

.PHONY: run
run:
	go run -tags dev ./cmd/momoko -conf ./configs

.PHONY: frontend
frontend:
	cd frontend && pnpm build

.PHONY: build
build:
	go build -trimpath -ldflags "-X main.Name=momoko -X main.Version=$(VERSION)" -o ./bin/ ./cmd/...

.PHONY: test
test:
	$(if $(GOFMT_FILES),$(error 这些文件需要 gofmt：$(GOFMT_FILES)))
	cd frontend && pnpm exec eslint . --max-warnings=0
	cd frontend && pnpm build
	go vet ./...
	go test ./...
