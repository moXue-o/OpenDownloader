.PHONY: all build test clean install run zip

APP_NAME := opendownloader
VERSION := $(shell git describe --tags --always --dirty)
BUILD_TIME := $(shell powershell -Command "(Get-Date -UTC).ToString('yyyy-MM-dd_HH:mm:ss')")
GO_LDFLAGS := -ldflags "-s -w -X main.version=$(VERSION) -X main.buildTime=$(BUILD_TIME)"

BUILD_DIR := ../release/build/windows-amd64
DIST_DIR := ../release/dist

GO := go
GOTEST := $(GO) test
GOBUILD := $(GO) build $(GO_LDFLAGS)
GOFMT := gofmt

all: test build

clean:
	powershell -Command "Remove-Item -Recurse -Force $(BUILD_DIR), $(DIST_DIR), cover.out -ErrorAction SilentlyContinue"

deps:
	$(GO) mod download
	$(GO) mod tidy

fmt:
	$(GOFMT) -s -w .

test:
	$(GOTEST) -v -race -coverprofile=cover.out ./...

cover: test
	$(GO) tool cover -html=cover.out -o coverage.html

build:
	powershell -Command "New-Item -ItemType Directory -Path $(BUILD_DIR), $(DIST_DIR) -Force | Out-Null"
	GOOS=windows GOARCH=amd64 $(GOBUILD) -o $(BUILD_DIR)/$(APP_NAME).exe ./cmd/tui
	powershell -Command "Copy-Item -Path $(BUILD_DIR)/$(APP_NAME).exe -Destination $(DIST_DIR)/ -Force"
	powershell -Command "Copy-Item -Path configs/config.yaml -Destination $(DIST_DIR)/ -Force"

zip: build
	powershell -Command "Compress-Archive -Path $(DIST_DIR)/* -DestinationPath $(DIST_DIR)/$(APP_NAME)-$(VERSION)-windows-amd64.zip -Force"

run:
	$(GO) run ./cmd/tui/main.go

install: build
	powershell -Command "New-Item -ItemType Directory -Path $(USERPROFILE)\AppData\Local\opendownloader -Force | Out-Null; Copy-Item -Path $(BUILD_DIR)/$(APP_NAME).exe -Destination $(USERPROFILE)\AppData\Local\opendownloader\ -Force"

help:
	@echo "OpenDownloader Makefile"
	@echo ""
	@echo "Targets:"
	@echo "  all       - 运行 test 和 build"
	@echo "  clean     - 清理构建产物"
	@echo "  deps      - 下载依赖"
	@echo "  fmt       - 格式化代码"
	@echo "  test      - 运行测试"
	@echo "  cover     - 生成测试覆盖率报告"
	@echo "  build     - 构建 Windows 版本"
	@echo "  zip       - 打包为 ZIP 便携版"
	@echo "  run       - 运行 TUI 界面"
	@echo "  install   - 安装到本地"
