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
    Write-Log "Checking build dependencies..."

    if (-not (Test-CommandExists "go")) {
        Write-Log "Error: Go is not installed or not in PATH" -Level "ERROR"
        Write-Log "Please download and install Go 1.21+ from https://go.dev/dl/" -Level "WARN"
        $script:EXIT_CODE = 1
        return $false
    }

    $goVersion = go version
    Write-Log "Go version: $goVersion"

    $goMajor = [int]($goVersion -replace '.*go(\d+)\.(\d+).*', '$1')
    $goMinor = [int]($goVersion -replace '.*go(\d+)\.(\d+).*', '$2')
    if ($goMajor -lt 1 -or ($goMajor -eq 1 -and $goMinor -lt 21)) {
        Write-Log "Warning: Go version below 1.21 may have compatibility issues" -Level "WARN"
    }

    if (-not (Test-CommandExists "git")) {
        Write-Log "Warning: Git not installed, version will be 'unknown'" -Level "WARN"
    }

    if (-not (Test-Path (Join-Path $APP_DIR "go.mod"))) {
        Write-Log "Error: go.mod not found, not a Go project" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }

    Write-Log "Dependency check complete"
    return $true
}

function Check-DiskSpace {
    Write-Log "Checking disk space..."
    $driveLetter = (Split-Path -Qualifier (Resolve-Path $SRC_DIR)).TrimEnd(':')
    $disk = Get-PSDrive -Name $driveLetter
    $freeMB = [math]::Round($disk.Free / 1MB, 2)

    if ($freeMB -lt 100) {
        Write-Log "Warning: Low disk space, $freeMB MB remaining" -Level "WARN"
    } else {
        Write-Log "Disk space sufficient: $freeMB MB"
    }
}

function Check-Network {
    Write-Log "Checking network connection..."
    try {
        $response = Invoke-WebRequest -Uri "https://go.dev" -UseBasicParsing -TimeoutSec 5
        if ($response.StatusCode -eq 200) {
            Write-Log "Network connection normal"
            return $true
        }
    } catch {
        Write-Log "Warning: Cannot connect to go.dev, dependency download may fail" -Level "WARN"
    }
    return $false
}

function Clean {
    Write-Log "Cleaning build directories..."
    try {
        if (Test-Path $BUILD_DIR) {
            Remove-Item -Recurse -Force $BUILD_DIR -ErrorAction Stop
            Write-Log "Cleaned: $BUILD_DIR"
        }
        if (Test-Path $DIST_DIR) {
            Remove-Item -Recurse -Force $DIST_DIR -ErrorAction Stop
            Write-Log "Cleaned: $DIST_DIR"
        }
        Write-Log "Clean complete"
    } catch {
        Write-Log "Clean failed: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }
    return $true
}

function DownloadDeps {
    Write-Log "Downloading dependencies..."
    Push-Location $APP_DIR
    try {
        go mod download
        if ($LASTEXITCODE -ne 0) {
            Write-Log "go mod download failed" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }

        go mod tidy
        if ($LASTEXITCODE -ne 0) {
            Write-Log "go mod tidy failed" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }

        Write-Log "Dependencies downloaded"
        return $true
    } catch {
        Write-Log "Dependency download failed: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    } finally {
        Pop-Location
    }
}

function Build {
    Write-Log "Building main program..."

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
            Write-Log "Build failed" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }

        Copy-Item -Path "$BUILD_DIR\$APP_NAME.exe" -Destination $DIST_DIR\ -Force
        if (Test-Path "$APP_DIR\configs\config.yaml") {
            Copy-Item -Path "$APP_DIR\configs\config.yaml" -Destination $DIST_DIR\ -Force
            Write-Log "Config file copied"
        } else {
            Write-Log "Warning: configs/config.yaml not found" -Level "WARN"
        }

        Write-Log "Build complete"
        return $true
    } catch {
        Write-Log "Build failed: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }
}

function Zip {
    Write-Log "Packaging ZIP..."
    try {
        $version = git describe --tags --always --dirty 2>$null
        if (-not $version) {
            $version = "unknown"
        }
        $zipPath = "$DIST_DIR\$APP_NAME-$version-windows-amd64.zip"

        Compress-Archive -Path "$DIST_DIR\*" -DestinationPath $zipPath -Force
        Write-Log "ZIP package created: $zipPath"

        $hash = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash
        $hashPath = "$zipPath.sha256"
        $hash | Out-File $hashPath -Encoding utf8
        Write-Log "Checksum generated: $hashPath"

        return $true
    } catch {
        Write-Log "Package failed: $_" -Level "ERROR"
        $script:EXIT_CODE = 1
        return $false
    }
}

function Verify {
    Write-Log "Verifying build artifact..."

    try {
        if (-not (Test-Path "$BUILD_DIR\$APP_NAME.exe")) {
            Write-Log "Error: Build artifact not found" -Level "ERROR"
            $script:EXIT_CODE = 1
            return $false
        }

        $fileInfo = Get-Item "$BUILD_DIR\$APP_NAME.exe"
        Write-Log "Build artifact: $($fileInfo.Name) ($($fileInfo.Length) bytes)"

        $bytes = [System.IO.File]::ReadAllBytes("$BUILD_DIR\$APP_NAME.exe")
        $peHeader = $bytes[0x3C..0x3F]
        $peOffset = [BitConverter]::ToUInt32($peHeader, 0)
        $machineType = $bytes[($peOffset + 0x4)..($peOffset + 0x5)]
        $machineValue = [BitConverter]::ToUInt16($machineType, 0)

        if ($machineValue -eq 0x8664) {
            Write-Log "Architecture: x64 (correct)"
        } else {
            Write-Log "Warning: Architecture may be incorrect (0x$($machineValue.ToString('X4')))" -Level "WARN"
        }

        Write-Log "Verification complete"
        return $true
    } catch {
        Write-Log "Verification failed: $_" -Level "ERROR"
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
            Write-Log "Unknown action: $Action" -Level "ERROR"
            Write-Log "Available actions: clean, deps, build, zip, verify, all" -Level "WARN"
            $script:EXIT_CODE = 1
        }
    }
} catch {
    Write-Log "Build failed: $_" -Level "ERROR"
    $script:EXIT_CODE = 1
}

exit $script:EXIT_CODE
