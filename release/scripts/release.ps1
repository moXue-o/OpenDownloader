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
