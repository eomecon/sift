# sift 的本地构建入口。
#
# 这里的目标和 CI 一一对应：`make check` 就是 GitHub Actions 跑的那套门槛，
# 在本地先过一遍，就不用等推送后才知道挂了。

SHELL := /bin/sh

BIN     := sift
GOBIN   := ./$(BIN)

# 版本取最近的 tag；没有 tag 时退化成提交哈希，工作区有未提交修改就带 dirty 后缀。
# 去掉前导 v，`sift version` 输出的是裸版本号（0.1.0 而不是 v0.1.0）。
# override 让命令行传入的 VERSION 同样去掉前缀（make build VERSION=v0.1.0 → 0.1.0）。
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null)
override VERSION := $(patsubst v%,%,$(VERSION))

# 版本号由链接期注入，路径必须和 internal/version 里的变量完全一致。
# 写成变量是因为 build 和 snapshot 两处都要用，改路径时只改这一行。
LDVERSION := github.com/eomecon/sift/internal/version.Version
LDFLAGS   := -X $(LDVERSION)=$(VERSION)

# 发布产物的六个目标，和 .github/workflows/release.yml 的 matrix 保持一致。
TARGETS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64

# 所有目标都是动作而不是文件名；列出来避免目录里有同名文件时 make 误判为最新。
.PHONY: help build vet test fmt check snapshot clean

# 不带参数时 `make` 打帮助，而不是默默编译。默认目标对新手更友好。
.DEFAULT_GOAL := help

## help: 列出所有目标
help:
	@echo "sift  版本 $(VERSION)"
	@echo
	@grep -E '^## ' $(MAKEFILE_LIST) | sed -E 's/^## //' \
	  | awk -F': ' '{printf "  make %-10s %s\n", $$1, $$2}'

## build: 编译到 ./sift，版本从 git tag 注入
build:
	go build -ldflags "$(LDFLAGS)" -o $(GOBIN) .
	@$(GOBIN) version

## vet: go vet 整个模块
vet:
	go vet ./...

## test: 跑单元测试和集成测试
test:
	go test ./...

## fmt: 格式化全部 Go 文件（会改写文件，先提交）
fmt:
	gofmt -w $$(find . -name '*.go' -not -path './.git/*')

## check: 提交前的门槛，和 CI 完全一致（build + vet + test + gofmt）
check: build vet test
	@unformatted=$$(gofmt -l $$(find . -name '*.go' -not -path './.git/*')); \
	if [ -n "$$unformatted" ]; then \
	  echo "这些文件没有格式化，跑 make fmt：" >&2; \
	  echo "$$unformatted" >&2; \
	  exit 1; \
	fi; \
	echo "gofmt: 干净"

## snapshot: 本地交叉编译六个目标到 dist/，并生成 checksums.txt（不发布）
#
# 产物和 release workflow 完全一致，用来在打 tag 之前先验证发布链路：
# CGO_ENABLED=0 保证静态链接、-trimpath 去掉本机路径、-s -w 去掉调试信息。
# Windows 的包内文件叫 sift.exe，其余叫 sift；打包后删掉裸二进制，dist/ 只留最终产物。
snapshot:
	rm -rf dist && mkdir -p dist
	@set -e; for target in $(TARGETS); do \
	  os=$${target%/*}; arch=$${target#*/}; \
	  echo "==> $$os/$$arch"; \
	  if [ "$$os" = windows ]; then out=dist/$(BIN).exe; else out=dist/$(BIN); fi; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
	    go build -trimpath -ldflags "-s -w $(LDFLAGS)" -o "$$out" .; \
	  tar -czf "dist/$(BIN)_$${os}_$${arch}.tar.gz" -C dist $$(basename "$$out"); \
	  rm -f "$$out"; \
	done
	@cd dist && sha256sum $(BIN)_*.tar.gz > checksums.txt && cat checksums.txt

## clean: 删掉二进制和 dist/
clean:
	rm -rf $(GOBIN) $(BIN).exe dist
