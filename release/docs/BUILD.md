# OpenDownloader 打包文档

## 目录

1. [概述](#1-概述)
2. [构建环境](#2-构建环境)
3. [Windows 打包](#3-windows-打包)
4. [错误处理](#4-错误处理)
5. [CI/CD 配置](#5-cicd-配置)

---

## 1. 概述

OpenDownloader 是一个基于 Go 语言开发的命令行下载工具，支持 HTTP/HTTPS 协议下载。本文档详细描述如何在 Windows 平台上进行打包和发布。

发布形式：**单文件 EXE**（无需安装，直接运行）

---

## 2. 构建环境

### 2.1 依赖工具

**Go 环境**：

```go
// go.mod
module opendownloader

go 1.21

require (
    gorm.io/driver/sqlite v1.5.4
    gorm.io/gorm v1.25.5
)

require (
    github.com/glebarez/sqlite v1.9.0
)
```

**重要**: 由于 `gorm.io/driver/sqlite` 默认使用 CGO 版本的 SQLite，在 Windows 上交叉编译或无 MSVC 环境时会失败。建议使用纯 Go 版本的 SQLite 驱动 `github.com/glebarez/sqlite`，修改 `internal/database/db.go` 中的导入：

```go
// 修改前
import (
    "gorm.io/driver/sqlite"
    "gorm.io/gorm"
)

// 修改后
import (
    "github.com/glebarez/sqlite"
    "gorm.io/gorm"
)
```

### 2.2 Makefile

```makefile
.PHONY: all build test clean install run zip

APP_NAME := opendownloader
VERSION := $(shell git describe --tags --always --dirty)
BUILD_TIME := $(shell powershell -Command "(Get-Date -UTC).ToString('yyyy-MM-dd_HH:mm:ss')")
GO_LDFLAGS := -ldflags "-s -w -X main.version=$(VERSION) -X main.buildTime=$(BUILD_TIME)"

BUILD_DIR := ./build/windows-amd64
DIST_DIR := ./dist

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
```

---

## 3. Windows 打包

### 3.1 构建流程

1. **清理构建目录**
2. **下载依赖**
3. **构建主程序**
4. **复制配置文件**
5. **打包为 ZIP**

### 3.2 PowerShell 构建脚本

```powershell
# scripts/build.ps1

param(
    [string]$Action = "build"
)

$ErrorActionPreference = "Stop"

$APP_NAME = "opendownloader"
$BUILD_DIR = "./build/windows-amd64"
$DIST_DIR = "./dist"

function Write-Log {
    param([string]$Message, [string]$Level = "INFO")
    $timestamp = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
    $color = switch ($Level) {
        "ERROR" { [ConsoleColor]::Red }
        "WARN"  { [ConsoleColor]::Yellow }
        "INFO"  { [ConsoleColor]::Green }
        default { [ConsoleColor]::White }
    }
    Write-Host "[$timestamp] [$Level] $Message" -ForegroundColor $color
}

function Test-CommandExists {
    param([string]$Command)
    $exists = $null -ne (Get-Command $Command -ErrorAction SilentlyContinue)
    return $exists
}

function Check-Deps {
    Write-Log "检查构建依赖..."

    if (-not (Test-CommandExists "go")) {
        Write-Log "错误: Go 未安装或未添加到 PATH" -Level "ERROR"
        Write-Log "请从 https://go.dev/dl/ 下载并安装 Go 1.21+" -Level "WARN"
        $script:EXIT_CODE = 1
        return $false
    }

    $goVersion = go version
    Write-Log "Go 版本: $goVersion"

    $goMajor = [int]($goVersion -replace 'go(\d+)\.(\d+).*', '$1')
    $goMinor = [int]($goVersion -replace 'go(\d+)\.(\d+).*', '$2')
    if ($goMajor -lt 1 -or ($goMajor -eq 1 -and $goMinor -lt 21)) {
        Write-Log "警告: Go 版本低于 1.21，可能存在兼容性问题" -Level "WARN"
    }

    if (-not (Test-CommandExists "git")) {
        Write-Log "警告: Git 未安装，版本号将使用 'unknown'" -Level "WARN"
    }

    if (-not (Test-Path "go.mod")) {
        Write-Log "错误: 未找到 go.mod，当前目录不是 Go 项目" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }

    if (-not (Test-Path "go.sum")) {
        Write-Log "警告: 未找到 go.sum，将执行 go mod tidy 生成" -Level "WARN"
    }

    Write-Log "依赖检查完成"
    return $true
}

function Check-DiskSpace {
    Write-Log "检查磁盘空间..."
    $disk = Get-PSDrive -Name (Split-Path -Qualifier $BUILD_DIR)
    $freeMB = [math]::Round($disk.Free / 1MB, 2)
    
    if ($freeMB -lt 100) {
        Write-Log "警告: 磁盘空间不足，剩余 $freeMB MB" -Level "WARN"
    } else {
        Write-Log "磁盘空间充足: $freeMB MB"
    }
}

function Check-Network {
    Write-Log "检查网络连接..."
    try {
        $response = Invoke-WebRequest -Uri "https://go.dev" -UseBasicParsing -TimeoutSec 5
        if ($response.StatusCode -eq 200) {
            Write-Log "网络连接正常"
            return $true
        }
    } catch {
        Write-Log "警告: 无法连接到 go.dev，依赖下载可能失败" -Level "WARN"
    }
    return $false
}

function Clean {
    Write-Log "清理构建目录..."
    try {
        if (Test-Path $BUILD_DIR) {
            Remove-Item -Recurse -Force $BUILD_DIR -ErrorAction Stop
            Write-Log "已清理: $BUILD_DIR"
        }
        if (Test-Path $DIST_DIR) {
            Remove-Item -Recurse -Force $DIST_DIR -ErrorAction Stop
            Write-Log "已清理: $DIST_DIR"
        }
        if (Test-Path "cover.out") {
            Remove-Item -Force "cover.out" -ErrorAction Stop
            Write-Log "已清理: cover.out"
        }
        Write-Log "清理完成"
    } catch {
        Write-Log "清理失败: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }
    return $true
}

function DownloadDeps {
    Write-Log "下载依赖..."
    try {
        go mod download
        if ($LASTEXITCODE -ne 0) {
            Write-Log "go mod download 失败" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }
        
        go mod tidy
        if ($LASTEXITCODE -ne 0) {
            Write-Log "go mod tidy 失败" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }
        
        Write-Log "依赖下载完成"
        return $true
    } catch {
        Write-Log "依赖下载失败: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }
}

function Build {
    Write-Log "构建主程序..."

    try {
        $version = git describe --tags --always --dirty 2>$null
        if (-not $version) {
            $version = "unknown"
        }
        $buildTime = Get-Date -UTC -Format "yyyy-MM-dd_HH:mm:ss"

        New-Item -ItemType Directory -Path $BUILD_DIR, $DIST_DIR -Force | Out-Null

        go build -ldflags "-s -w -X main.version=$version -X main.buildTime=$buildTime" -o "$BUILD_DIR\$APP_NAME.exe" ./cmd/tui

        if ($LASTEXITCODE -ne 0) {
            Write-Log "构建失败" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }

        Copy-Item -Path "$BUILD_DIR\$APP_NAME.exe" -Destination $DIST_DIR\ -Force
        if (Test-Path "configs\config.yaml") {
            Copy-Item -Path "configs\config.yaml" -Destination $DIST_DIR\ -Force
            Write-Log "已复制配置文件"
        } else {
            Write-Log "警告: 未找到 configs/config.yaml" -Level "WARN"
        }

        Write-Log "构建完成"
        return $true
    } catch {
        Write-Log "构建失败: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }
}

function Zip {
    Write-Log "打包 ZIP..."
    try {
        $version = git describe --tags --always --dirty 2>$null
        if (-not $version) {
            $version = "unknown"
        }
        $zipPath = "$DIST_DIR\$APP_NAME-$version-windows-amd64.zip"
        
        Compress-Archive -Path "$DIST_DIR\*" -DestinationPath $zipPath -Force
        Write-Log "ZIP 包已创建: $zipPath"
        
        $hash = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash
        $hashPath = "$zipPath.sha256"
        $hash | Out-File $hashPath -Encoding utf8
        Write-Log "校验和已生成: $hashPath"
        
        return $true
    } catch {
        Write-Log "打包失败: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }
}

function Verify {
    Write-Log "验证构建产物..."

    try {
        if (-not (Test-Path "$BUILD_DIR\$APP_NAME.exe")) {
            Write-Log "错误: 未找到构建产物" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }

        $fileInfo = Get-Item "$BUILD_DIR\$APP_NAME.exe"
        Write-Log "构建产物: $($fileInfo.Name) ($($fileInfo.Length) bytes)"

        $peHeader = [System.IO.File]::ReadAllBytes("$BUILD_DIR\$APP_NAME.exe")[0x3C..0x3F]
        $peOffset = [BitConverter]::ToUInt32($peHeader, 0)
        $machineType = [System.IO.File]::ReadAllBytes("$BUILD_DIR\$APP_NAME.exe")[$peOffset + 0x4..$peOffset + 0x5]
        $machineValue = [BitConverter]::ToUInt16($machineType, 0)
        
        if ($machineValue -eq 0x8664) {
            Write-Log "架构验证: x64 (正确)"
        } else {
            Write-Log "警告: 架构可能不正确 (0x$($machineValue.ToString('X4')))" -Level "WARN"
        }

        Write-Log "验证完成"
        return $true
    } catch {
        Write-Log "验证失败: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }
}

$script:EXIT_CODE = 0

try {
    Check-DiskSpace
    Check-Network
    
    if (-not (Check-Deps)) {
        exit $script:EXIT_CODE
    }

    switch ($Action) {
        "clean" {
            Clean
        }
        "deps" {
            DownloadDeps
        }
        "build" {
            Build
        }
        "zip" {
            Build
            Zip
        }
        "verify" {
            Verify
        }
        "all" {
            Clean
            DownloadDeps
            Build
            Zip
            Verify
        }
        default {
            Write-Log "未知操作: $Action" -Level "ERROR"
            Write-Log "可用操作: clean, deps, build, zip, verify, all" -Level "WARN"
            $script:EXIT_CODE = 1
        }
    }
} catch {
    Write-Log "构建失败: $_" -Level "ERROR"
    $script:EXIT_CODE = 1
}

exit $script:EXIT_CODE
```

---

## 4. 错误处理

### 4.1 错误分类

| 错误类别 | 严重程度 | 描述 |
|---------|---------|------|
| **环境错误** | 致命 | 缺少必要工具或依赖 |
| **编译错误** | 致命 | Go 编译失败 |
| **资源错误** | 严重 | 磁盘空间不足、文件被占用 |
| **网络错误** | 中等 | 依赖下载失败 |
| **配置错误** | 中等 | 配置文件缺失或格式错误 |

### 4.2 常见错误及解决方案

#### 4.2.1 Go 环境错误

| 错误信息 | 原因 | 解决方案 |
|---------|------|---------|
| `'go' 不是内部或外部命令，也不是可运行的程序` | Go 未安装或未添加到 PATH | 从 https://go.dev/dl/ 下载安装 Go 1.21+，并将 `%GOPATH%\bin` 和 `%GOROOT%\bin` 添加到 PATH |
| `go: go.mod file not found in current directory or any parent directory` | 当前目录不是 Go 项目 | 切换到项目根目录（包含 go.mod 的目录） |
| `go: version '1.21' is too new for module format 'go 1.19'` | Go 版本与 go.mod 中声明的版本不匹配 | 更新 go.mod 中的 go 版本或降级 Go 版本 |
| `go: missing Git command. See https://golang.org/s/gogetcmd` | Git 未安装 | 安装 Git：https://git-scm.com/download/win |

#### 4.2.2 编译错误

| 错误信息 | 原因 | 解决方案 |
|---------|------|---------|
| `exec: "gcc": executable file not found` | CGO 需要 GCC 编译器 | 使用 `github.com/glebarez/sqlite` 替代 `gorm.io/driver/sqlite`，或安装 MinGW |
| `undefined reference to sqlite3_*` | 使用了错误的 SQLite 驱动 | 修改 `internal/database/db.go`，将 `gorm.io/driver/sqlite` 替换为 `github.com/glebarez/sqlite` |
| `cannot find package "opendownloader/internal/xxx"` | 包路径错误 | 检查 import 路径是否正确，确保 `go.mod` 中的 module 名称正确 |
| `undefined: types.StatusDownloading` | 类型未定义 | 检查 `pkg/types/types.go` 是否正确定义了相关常量 |
| `too many arguments to return` | 返回值数量不匹配 | 检查函数签名和返回语句 |
| `assignment mismatch: 2 variables but 1 value` | 赋值变量数量不匹配 | 检查赋值语句左右两侧的变量和返回值数量 |

#### 4.2.3 资源错误

| 错误信息 | 原因 | 解决方案 |
|---------|------|---------|
| `Access to the path 'build\windows-amd64\opendownloader.exe' is denied` | 程序正在运行或文件被占用 | `taskkill /F /IM opendownloader.exe` 强制关闭程序 |
| `There is not enough space on the disk` | 磁盘空间不足 | 清理磁盘空间，至少需要 100MB 可用空间 |
| `Could not find a part of the path 'configs\config.yaml'` | 配置文件缺失 | 创建 `configs/config.yaml` 文件或从模板复制 |
| `Remove-Item : Cannot remove item ... : The directory is not empty` | 目录删除失败 | 使用 `-Force` 参数或手动删除目录 |

#### 4.2.4 网络错误

| 错误信息 | 原因 | 解决方案 |
|---------|------|---------|
| `go: module proxy: tls: failed to verify certificate` | 网络代理或 SSL 证书问题 | 设置 `GOPROXY=https://goproxy.cn,direct` 使用国内代理，或检查系统时间是否正确 |
| `go: download ... failed: unrecognized import path` | 无法访问外部包 | 检查网络连接，或配置 GOPROXY |
| `go: .../go.sum: no such file or directory` | go.sum 缺失 | 运行 `go mod tidy` 生成 go.sum |
| `go: verifying module: checksum mismatch` | 校验和不匹配 | 删除 `go.sum` 并重新运行 `go mod tidy`，或设置 `GOPRIVATE` 环境变量 |

#### 4.2.5 脚本执行错误

| 错误信息 | 原因 | 解决方案 |
|---------|------|---------|
| `execution of scripts is disabled on this system` | PowerShell 执行策略限制 | 以管理员身份运行：`Set-ExecutionPolicy RemoteSigned` |
| `The term '. .\scripts\build.ps1' is not recognized` | 点源语法错误 | 使用正确语法：`. .\scripts\build.ps1`（注意第一个点后面有空格） |
| `function Test-CommandExists is not recognized` | 脚本未正确导入 | 确保使用点源语法导入脚本：`. .\scripts\build.ps1` |

### 4.3 调试技巧

#### 4.3.1 环境检查

```powershell
# 检查 Go 版本和安装路径
go version
go env

# 检查 Git 版本
git --version

# 检查 PATH 中的关键工具
Get-Command go, git, powershell | Select-Object Name, Source

# 检查磁盘空间
Get-PSDrive C | Select-Object Used, Free, @{Name='FreeGB';Expression={[math]::Round($_.Free/1GB,2)}}

# 检查网络连接
Invoke-WebRequest -Uri "https://go.dev" -UseBasicParsing | Select-Object StatusCode
```

#### 4.3.2 构建调试

```powershell
# 启用详细输出
go build -v ./cmd/tui

# 检查编译时的依赖解析
go list -m all

# 检查可执行文件信息
(Get-Item "build\windows-amd64\opendownloader.exe").Length
(Get-Item "build\windows-amd64\opendownloader.exe").LastWriteTime

# 检查文件哈希
Get-FileHash -Path "build\windows-amd64\opendownloader.exe" -Algorithm SHA256
```

#### 4.3.3 问题排查流程

```
1. 确认当前目录是否正确（包含 go.mod）
   └─> ls -la

2. 检查 Go 环境
   └─> go version && go env

3. 检查依赖状态
   └─> go mod tidy

4. 尝试简单编译
   └─> go build ./cmd/tui

5. 检查错误信息
   └─> 根据错误信息定位问题文件和行号

6. 搜索类似问题
   └─> 在 GitHub Issues 或 Stack Overflow 搜索错误关键词

7. 尝试清理重建
   └─> . .\scripts\build.ps1 -Action clean
       . .\scripts\build.ps1 -Action all
```

### 4.4 日志记录

构建脚本会自动生成彩色日志输出，包含以下信息：

- **时间戳**：`yyyy-MM-dd HH:mm:ss` 格式
- **日志级别**：INFO（绿色）、WARN（黄色）、ERROR（红色）
- **消息内容**：详细描述当前操作和结果

### 4.5 预检查清单

在执行构建前，建议检查以下项目：

| 检查项 | 检查方法 | 预期结果 |
|--------|---------|---------|
| Go 已安装 | `go version` | 显示 Go 1.21+ |
| Git 已安装 | `git --version` | 显示版本号 |
| go.mod 存在 | `Test-Path go.mod` | `True` |
| 磁盘空间充足 | `Get-PSDrive C` | 至少 100MB 可用 |
| 网络连接正常 | `Invoke-WebRequest go.dev` | 状态码 200 |
| PowerShell 执行策略 | `Get-ExecutionPolicy` | `RemoteSigned` 或更宽松 |
| 程序未运行 | `Get-Process opendownloader -ErrorAction SilentlyContinue` | 无输出 |

---

## 5. CI/CD 配置

### 5.1 GitHub Actions 工作流

**PR 检查工作流**：

```yaml
name: PR Check

on:
  pull_request:
    branches: [ main ]

jobs:
  check:
    runs-on: windows-latest
    steps:
      - name: Checkout code
        uses: actions/checkout@v4
      
      - name: Set up Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.21'
      
      - name: Cache Go modules
        uses: actions/cache@v4
        with:
          path: |
            ~/go/pkg/mod
            ~/.cache/go-build
          key: ${{ runner.os }}-go-${{ hashFiles('**/go.sum') }}
          restore-keys: |
            ${{ runner.os }}-go-
      
      - name: Format check
        run: |
          $diff = gofmt -d ./...
          if ($diff) {
            Write-Host "Code formatting issues found:"
            Write-Host $diff
            exit 1
          }
      
      - name: Lint
        run: |
          go install golang.org/x/lint/golint@latest
          golint ./...
      
      - name: Tests
        run: go test -v -race ./...
      
      - name: Build
        run: go build -ldflags "-s -w" -o NUL ./cmd/tui
```

**发布工作流**：

```yaml
name: Release

on:
  push:
    tags:
      - 'v*'

jobs:
  build:
    runs-on: windows-latest
    steps:
      - name: Checkout code
        uses: actions/checkout@v4
      
      - name: Set up Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.21'
          check-latest: true

      - name: Cache Go modules
        uses: actions/cache@v4
        with:
          path: |
            ~/go/pkg/mod
            ~/.cache/go-build
          key: ${{ runner.os }}-go-${{ hashFiles('**/go.sum') }}
          restore-keys: |
            ${{ runner.os }}-go-

      - name: Install dependencies
        run: go mod download

      - name: Build
        run: |
          $buildTime = Get-Date -UTC -Format "yyyy-MM-dd_HH:mm:ss"
          go build -ldflags "-s -w -X main.version=${{ github.ref_name }} -X main.buildTime=$buildTime" -o "$env:BUILD_DIR\opendownloader.exe" .\cmd\tui
          
          if (-not (Test-Path "$env:BUILD_DIR\opendownloader.exe")) {
              throw "构建失败"
          }
          Write-Host "构建验证通过: $(Get-Item "$env:BUILD_DIR\opendownloader.exe").Length bytes"
        env:
          BUILD_DIR: build\windows-amd64

      - name: Create ZIP package
        run: |
          New-Item -ItemType Directory -Path $env:DIST_DIR -Force | Out-Null
          Copy-Item -Path "$env:BUILD_DIR\opendownloader.exe" -Destination $env:DIST_DIR\ -Force
          if (Test-Path "configs\config.yaml") {
              Copy-Item -Path "configs\config.yaml" -Destination $env:DIST_DIR\ -Force
          }
          
          $zipPath = "$env:DIST_DIR\opendownloader-${{ github.ref_name }}-windows-amd64.zip"
          Compress-Archive -Path "$env:DIST_DIR\*" -DestinationPath $zipPath -Force
          
          if (-not (Test-Path $zipPath)) {
              throw "ZIP 打包失败"
          }
          Write-Host "ZIP 包已创建: $zipPath"
        env:
          BUILD_DIR: build\windows-amd64
          DIST_DIR: dist

      - name: Generate checksums
        run: |
          $zipPath = "$env:DIST_DIR\opendownloader-${{ github.ref_name }}-windows-amd64.zip"
          
          $zipHash = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash
          $zipHash | Out-File "$zipPath.sha256" -Encoding utf8
          Write-Host "ZIP 校验和: $zipHash"
          "EXE_HASH=$zipHash" | Out-File -FilePath $env:GITHUB_OUTPUT -Encoding utf8 -Append
        id: checksums
        env:
          DIST_DIR: dist

      - name: Sign artifacts
        if: ${{ secrets.CODE_SIGNING_CERTIFICATE }}
        run: |
          $cert = [System.Convert]::FromBase64String("${{ secrets.CODE_SIGNING_CERTIFICATE }}")
          $certPath = "$env:TEMP\signing.pfx"
          [System.IO.File]::WriteAllBytes($certPath, $cert)

          $signtoolPath = "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.0.22621.0\x64\signtool.exe"
          if (-not (Test-Path $signtoolPath)) {
            $signtoolPath = (Get-ChildItem -Path "${env:ProgramFiles(x86)}\Windows Kits\10\bin" -Filter "signtool.exe" -Recurse | Select-Object -First 1).FullName
          }

          & $signtoolPath sign /f $certPath /p "${{ secrets.CODE_SIGNING_PASSWORD }}" /t "http://timestamp.digicert.com" /v "$env:BUILD_DIR\opendownloader.exe"

          Remove-Item $certPath -Force
        env:
          BUILD_DIR: build\windows-amd64

      - name: Create GitHub Release
        uses: softprops/action-gh-release@v1
        with:
          name: "Release ${{ github.ref_name }}"
          body: |
            ## What's Changed

            - See [CHANGELOG.md](CHANGELOG.md) for details

            ## Downloads

            - **Windows Portable**: opendownloader-${{ github.ref_name }}-windows-amd64.zip

            ## Checksums

            ```
            SHA256(opendownloader-${{ github.ref_name }}-windows-amd64.zip) = ${{ steps.checksums.outputs.EXE_HASH }}
            ```
          files: |
            build/windows-amd64/opendownloader.exe
            dist/opendownloader-${{ github.ref_name }}-windows-amd64.zip
            dist/opendownloader-${{ github.ref_name }}-windows-amd64.zip.sha256

      - name: Upload artifacts
        uses: actions/upload-artifact@v4
        with:
          name: opendownloader-${{ github.ref_name }}
          path: |
            build/windows-amd64/opendownloader.exe
            dist/opendownloader-${{ github.ref_name }}-windows-amd64.zip
```

### 5.2 Release 脚本

```powershell
# scripts/release.ps1

param(
    [string]$Version
)

$ErrorActionPreference = "Stop"

if (-not $Version) {
    Write-Host "Usage: .\release.ps1 -Version <version>"
    exit 1
}

function Write-Log {
    param([string]$Message, [string]$Level = "INFO")
    $timestamp = Get-Date -Format "yyyy-MM-dd HH:mm:ss"
    $color = switch ($Level) {
        "ERROR" { [ConsoleColor]::Red }
        "WARN"  { [ConsoleColor]::Yellow }
        "INFO"  { [ConsoleColor]::Green }
        default { [ConsoleColor]::White }
    }
    Write-Host "[$timestamp] [$Level] $Message" -ForegroundColor $color
}

try {
    Write-Host "=================================="
    Write-Host "OpenDownloader 发布脚本"
    Write-Host "版本: $Version"
    Write-Host "=================================="

    Write-Host "`n1. 清理构建目录..."
    . .\scripts\build.ps1 -Action clean

    Write-Host "`n2. 下载依赖..."
    . .\scripts\build.ps1 -Action deps

    Write-Host "`n3. 构建主程序..."
    . .\scripts\build.ps1 -Action build

    Write-Host "`n4. 打包 ZIP..."
    . .\scripts\build.ps1 -Action zip

    Write-Host "`n5. 验证构建产物..."
    . .\scripts\build.ps1 -Action verify

    Write-Host "`n=================================="
    Write-Host "发布 v$Version 完成!" -ForegroundColor Green
    Write-Host "=================================="
    
    Write-Host "`n发布产物:"
    Write-Host "  - build/windows-amd64/opendownloader.exe"
    Write-Host "  - dist/opendownloader-$Version-windows-amd64.zip"
    Write-Host "  - dist/opendownloader-$Version-windows-amd64.zip.sha256"
} catch {
    Write-Host "`n发布失败: $_" -ForegroundColor Red
    exit 1
}
```

---

## 附录

### 文件结构

```
OpenDownloader/
├── build/
│   └── windows-amd64/
├── configs/
│   └── config.yaml
├── dist/
│   ├── opendownloader-1.0.0-windows-amd64.exe
│   └── opendownloader-1.0.0-windows-amd64.exe.sha256
├── scripts/
│   ├── build.ps1
│   └── release.ps1
├── Makefile
└── go.mod
```

### 命令速查表

| 命令 | 说明 |
|------|------|
| `make build` | 构建单文件 EXE |
| `make clean` | 清理构建产物 |
| `make test` | 运行测试 |
| `make install` | 安装到本地 |
| `. .\scripts\build.ps1 -Action clean` | 清理（PowerShell） |
| `. .\scripts\build.ps1 -Action build` | 构建单文件 EXE（PowerShell） |
| `. .\scripts\release.ps1 -Version 1.0.0` | 发布脚本 |
| `taskkill /F /IM opendownloader.exe` | 强制关闭程序 |
| `go mod tidy` | 整理依赖 |
| `go test -race ./...` | 运行带竞态检测的测试 |