#Requires -Version 5.1
param(
    [ValidateSet("build", "dev", "test", "relay-assets", "help")]
    [string]$Action = "build",
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64",
    [switch]$NSIS
)

$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$BinDir = Join-Path $RootDir "bin"
$RelayAssetsDir = Join-Path $BinDir "relay"
$BuildBinDir = Join-Path $RootDir "build\bin"

# Ensure Go bin directory is on PATH
$GoPath = (& go env GOPATH 2>$null)
if ($GoPath) {
    $GoBin = Join-Path $GoPath "bin"
    if (Test-Path $GoBin) {
        $env:PATH = "$GoBin;$env:PATH"
    }
}

function Require-Command {
    param([string]$Name, [string]$InstallHint)
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw "未找到命令 '$Name'。$InstallHint"
    }
}

function Require-Wails {
    if (-not (Get-Command "wails" -ErrorAction SilentlyContinue)) {
        Write-Host "==> 未找到 wails CLI，正在安装 Wails v2..." -ForegroundColor Cyan
        & go install github.com/wailsapp/wails/v2/cmd/wails@latest
        if ($LASTEXITCODE -ne 0) {
            throw "安装 Wails CLI 失败"
        }
    }
}

function Compress-GzipFile {
    param(
        [Parameter(Mandatory = $true)][string]$SourcePath,
        [Parameter(Mandatory = $true)][string]$DestinationPath
    )
    $inStream = [System.IO.File]::OpenRead($SourcePath)
    try {
        $outStream = [System.IO.File]::Create($DestinationPath)
        try {
            $gzip = New-Object System.IO.Compression.GzipStream($outStream, [System.IO.Compression.CompressionLevel]::Optimal)
            try {
                $inStream.CopyTo($gzip)
            } finally {
                $gzip.Dispose()
            }
        } finally {
            $outStream.Dispose()
        }
    } finally {
        $inStream.Dispose()
    }
}

function Invoke-GoBuild {
    param(
        [string]$GOOS,
        [string]$GOARCH,
        [string]$OutputPath,
        [string]$Package,
        [string]$LDFlags = "-s -w"
    )
    $prevGOOS = $env:GOOS
    $prevGOARCH = $env:GOARCH
    $prevCGO = $env:CGO_ENABLED
    try {
        $env:GOOS = $GOOS
        $env:GOARCH = $GOARCH
        $env:CGO_ENABLED = "0"
        Push-Location $RootDir
        try {
            & go build -trimpath -ldflags="$LDFlags" -o $OutputPath $Package
            if ($LASTEXITCODE -ne 0) {
                throw "go build 失败: $Package ($GOOS/$GOARCH)"
            }
        } finally {
            Pop-Location
        }
    } finally {
        $env:GOOS = $prevGOOS
        $env:GOARCH = $prevGOARCH
        $env:CGO_ENABLED = $prevCGO
    }
}

function Build-RelayAssets {
    Write-Host "==> 交叉编译并压缩 sp-relay 与 sp-node (linux/amd64, linux/arm64)..." -ForegroundColor Cyan
    New-Item -ItemType Directory -Force -Path $RelayAssetsDir | Out-Null

    foreach ($bin in @("sp-relay", "sp-node")) {
        foreach ($linuxArch in @("amd64", "arm64")) {
            $rawPath = Join-Path $RelayAssetsDir "$bin-linux-$linuxArch"
            $gzPath = "$rawPath.gz"
            Invoke-GoBuild -GOOS "linux" -GOARCH $linuxArch -OutputPath $rawPath -Package "./cmd/$bin"
            Compress-GzipFile -SourcePath $rawPath -DestinationPath $gzPath
            Remove-Item -Force $rawPath
        }
    }

    Write-Host "==> 编译 Windows 本机 sp.exe / sp-relay.exe / sp-node.exe (windows/$Arch)..." -ForegroundColor Cyan
    New-Item -ItemType Directory -Force -Path $BinDir | Out-Null
    Invoke-GoBuild -GOOS "windows" -GOARCH $Arch -OutputPath (Join-Path $BinDir "sp.exe") -Package "./cmd/sp"
    Invoke-GoBuild -GOOS "windows" -GOARCH $Arch -OutputPath (Join-Path $BinDir "sp-relay.exe") -Package "./cmd/sp-relay"
    Invoke-GoBuild -GOOS "windows" -GOARCH $Arch -OutputPath (Join-Path $BinDir "sp-node.exe") -Package "./cmd/sp-node"
}

function Invoke-Build {
    Require-Command -Name "go" -InstallHint "请先安装 Go 1.24+ (https://go.dev/dl/)"
    Require-Command -Name "node" -InstallHint "请先安装 Node.js 18+ (https://nodejs.org/)"
    Require-Wails

    Build-RelayAssets

    Write-Host "==> 编译 SSHPanel.exe (windows/$Arch)..." -ForegroundColor Cyan
    Push-Location $RootDir
    try {
        $wailsArgs = @("build", "-clean", "-platform", "windows/$Arch")
        if ($NSIS) {
            $wailsArgs += "-nsis"
        }
        & wails @wailsArgs
        if ($LASTEXITCODE -ne 0) {
            throw "wails build 失败"
        }
    } finally {
        Pop-Location
    }

    New-Item -ItemType Directory -Force -Path $BuildBinDir | Out-Null
    $targetRelayDir = Join-Path $BuildBinDir "relay"
    New-Item -ItemType Directory -Force -Path $targetRelayDir | Out-Null
    Copy-Item -Force (Join-Path $RelayAssetsDir "*.gz") $targetRelayDir
    Copy-Item -Force (Join-Path $BinDir "sp.exe") (Join-Path $BuildBinDir "sp.exe")

    Write-Host ""
    Write-Host "==> Windows 构建完成：" -ForegroundColor Green
    Write-Host "    桌面应用 : $(Join-Path $BuildBinDir 'SSHPanel.exe')"
    Write-Host "    sp CLI   : $(Join-Path $BuildBinDir 'sp.exe')"
    Write-Host "    Relay 端 : $(Join-Path $BinDir 'sp-relay.exe')"
    Write-Host "    Node  端 : $(Join-Path $BinDir 'sp-node.exe')"
    Write-Host "    内置资源 : $targetRelayDir\*.gz (请与 SSHPanel.exe 保持同目录以便一键部署自建 Relay)"
}

function Invoke-Dev {
    Require-Command -Name "go" -InstallHint "请先安装 Go 1.24+"
    Require-Command -Name "node" -InstallHint "请先安装 Node.js 18+"
    Require-Wails
    Write-Host "==> 启动 Wails Windows 开发模式（热重载）..." -ForegroundColor Cyan
    Push-Location $RootDir
    try {
        & wails dev
    } finally {
        Pop-Location
    }
}

function Invoke-Test {
    Require-Command -Name "go" -InstallHint "请先安装 Go 1.24+"
    Require-Command -Name "npx" -InstallHint "请先安装 Node.js 18+"
    Write-Host "==> 运行 Go 测试..." -ForegroundColor Cyan
    Push-Location $RootDir
    try {
        & go test -count=1 ./...
        if ($LASTEXITCODE -ne 0) {
            throw "Go 测试未通过"
        }
    } finally {
        Pop-Location
    }

    Write-Host "==> 检查前端 TypeScript 编译..." -ForegroundColor Cyan
    Push-Location (Join-Path $RootDir "frontend")
    try {
        & npx tsc --noEmit
        if ($LASTEXITCODE -ne 0) {
            throw "TypeScript 类型检查未通过"
        }
    } finally {
        Pop-Location
    }
    Write-Host "==> 全部检查通过" -ForegroundColor Green
}

function Show-Usage {
    @"
SSHPanel Windows 编译脚本 (PowerShell)

用法:
  .\build-windows.ps1                      编译 SSHPanel.exe、sp.exe 与内置 Linux Relay/Node 资源 (默认 amd64)
  .\build-windows.ps1 -Arch arm64          编译 Windows ARM64 版本
  .\build-windows.ps1 -NSIS                同时生成 NSIS Windows 安装包 (需已安装 makensis)
  .\build-windows.ps1 -Action dev          启动 Wails 热重载开发模式
  .\build-windows.ps1 -Action test         运行后端 Go 测试与前端 TypeScript 检查
  .\build-windows.ps1 -Action relay-assets 仅编译 sp / sp-relay / sp-node 与 Linux .gz 资源包
  .\build-windows.ps1 -Action help         显示帮助
"@
}

switch ($Action) {
    "build"        { Invoke-Build }
    "dev"          { Invoke-Dev }
    "test"         { Invoke-Test }
    "relay-assets" { Build-RelayAssets }
    "help"         { Show-Usage }
}
