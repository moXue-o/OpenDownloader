param(
    [string]$Action = "build"
)

$ErrorActionPreference = "Stop"

$APP_NAME = "opendownloader"
$SRC_DIR = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$APP_DIR = Join-Path $SRC_DIR "app"
$BUILD_DIR = Join-Path $SRC_DIR "release\build\windows-amd64"
$DIST_DIR = Join-Path $SRC_DIR "release\dist"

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

    $goMajor = [int]($goVersion -replace '.*go(\d+)\.(\d+).*', '$1')
    $goMinor = [int]($goVersion -replace '.*go(\d+)\.(\d+).*', '$2')
    if ($goMajor -lt 1 -or ($goMajor -eq 1 -and $goMinor -lt 21)) {
        Write-Log "警告: Go 版本低于 1.21，可能存在兼容性问题" -Level "WARN"
    }

    if (-not (Test-CommandExists "git")) {
        Write-Log "警告: Git 未安装，版本号将使用 'unknown'" -Level "WARN"
    }

    if (-not (Test-Path (Join-Path $APP_DIR "go.mod"))) {
        Write-Log "错误: 未找到 go.mod，当前不是 Go 项目" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }

    Write-Log "依赖检查完成"
    return $true
}

function Check-DiskSpace {
    Write-Log "检查磁盘空间..."
    $driveLetter = (Split-Path -Qualifier (Resolve-Path $SRC_DIR)).TrimEnd(':')
    $disk = Get-PSDrive -Name $driveLetter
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
    Push-Location $APP_DIR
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
    } finally {
        Pop-Location
    }
}

function Build {
    Write-Log "构建主程序..."

    try {
        $version = git describe --tags --always --dirty 2>$null
        if (-not $version) {
            $version = "unknown"
        }
        $buildTime = (Get-Date).ToUniversalTime().ToString("yyyy-MM-dd_HH:mm:ss")

        New-Item -ItemType Directory -Path $BUILD_DIR, $DIST_DIR -Force | Out-Null

        Push-Location $APP_DIR
        go build -ldflags "-s -w -X main.version=$version -X main.buildTime=$buildTime" -o "$BUILD_DIR\$APP_NAME.exe" ./cmd/tui
        $buildExitCode = $LASTEXITCODE
        Pop-Location

        if ($buildExitCode -ne 0) {
            Write-Log "构建失败" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }

        Copy-Item -Path "$BUILD_DIR\$APP_NAME.exe" -Destination $DIST_DIR\ -Force
        if (Test-Path "$APP_DIR\configs\config.yaml") {
            Copy-Item -Path "$APP_DIR\configs\config.yaml" -Destination $DIST_DIR\ -Force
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

        $bytes = [System.IO.File]::ReadAllBytes("$BUILD_DIR\$APP_NAME.exe")
        $peHeader = $bytes[0x3C..0x3F]
        $peOffset = [BitConverter]::ToUInt32($peHeader, 0)
        $machineType = $bytes[($peOffset + 0x4)..($peOffset + 0x5)]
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
