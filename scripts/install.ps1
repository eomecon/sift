# sift 的 Windows 安装脚本
#   irm https://raw.githubusercontent.com/eomecon/sift/main/scripts/install.ps1 | iex
#
# 可选环境变量：
#   SIFT_VERSION      指定版本，如 v0.1.0（默认：最新 release）
#   SIFT_INSTALL_DIR  安装目录（默认 %LOCALAPPDATA%\sift\bin）
#
# 下载的包会先用 release 的 checksums.txt 校验 sha256，不通过就中止。
# 解包用 Windows 10 1803+ 自带的 tar.exe（bsdtar），不需要管理员权限，
# 所有文件都在用户目录下。
#
# 这一版只走 GitHub Releases：不识别 gitee / gitcode 镜像，也没有按地区选源。

$ErrorActionPreference = "Stop"

$Repo = "eomecon/sift"
$Version = if ($env:SIFT_VERSION) { $env:SIFT_VERSION } else { "latest" }
$InstallDir = if ($env:SIFT_INSTALL_DIR) { $env:SIFT_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "sift\bin" }

function Say($msg) { Write-Host $msg }
function Ok($msg)  { Write-Host "[ok] $msg" -ForegroundColor Green }
function Fail($msg) { Write-Host "[!!] $msg" -ForegroundColor Red; exit 1 }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    "AMD64" { "amd64" }
    "ARM64" { "arm64" }
    default { Fail "不支持的架构: $($env:PROCESSOR_ARCHITECTURE)（支持 amd64 / arm64）" }
}

# 版本号校验：防止把奇怪的值拼进 URL。
if ($Version -ne "latest") {
    $normalized = $Version -replace '^v', ''
    if ($normalized -notmatch '^[0-9][0-9A-Za-z.+-]*$') {
        Fail "无效的版本号: $Version"
    }
}

$asset = "sift_windows_$arch.tar.gz"
if ($Version -eq "latest") {
    $base = "https://github.com/$Repo/releases/latest/download"
} else {
    $base = "https://github.com/$Repo/releases/download/$Version"
}
$url = "$base/$asset"
$sumsUrl = "$base/checksums.txt"

Say "==> 安装 sift（windows/$arch, $Version）"
Say "    $url"

$work = Join-Path $env:TEMP ("sift-install-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $work -Force | Out-Null
try {
    $archive = Join-Path $work $asset
    try {
        Invoke-WebRequest -Uri $url -OutFile $archive -UseBasicParsing
    } catch {
        Fail "下载失败: $($_.Exception.Message)"
    }

    # 校验下载的包：release 同时发布 checksums.txt，必须逐字节对上才解包。
    $sumsFile = Join-Path $work "checksums.txt"
    try {
        Invoke-WebRequest -Uri $sumsUrl -OutFile $sumsFile -UseBasicParsing
    } catch {
        Fail "下载校验和失败: $($_.Exception.Message)"
    }
    $expected = $null
    foreach ($line in Get-Content $sumsFile) {
        $parts = ($line.Trim() -split '\s+')
        if ($parts.Count -ge 2 -and $parts[-1].TrimStart('*') -eq $asset) {
            $expected = $parts[0].ToLower()
        }
    }
    if (-not $expected) { Fail "checksums.txt 里没有 $asset，已中止安装" }
    $got = (Get-FileHash -Path $archive -Algorithm SHA256).Hash.ToLower()
    if ($got -ne $expected) { Fail "校验和不匹配：下载的包与 release 不一致，已中止安装" }
    Ok "校验和通过"

    try {
        tar -xzf $archive -C $work
    } catch {
        Fail "解包失败（需要 Windows 10 1803+ 自带的 tar.exe）: $($_.Exception.Message)"
    }

    $exe = Join-Path $work "sift.exe"
    if (-not (Test-Path $exe)) { Fail "压缩包里没有 sift.exe" }

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    $target = Join-Path $InstallDir "sift.exe"
    # 旧版本先备份再覆盖，装坏了还能退回去。
    if (Test-Path $target) {
        $stamp = Get-Date -Format "yyyyMMddHHmmss"
        Move-Item $target "$target.bak-$stamp" -Force
    }
    Copy-Item $exe $target -Force

    # 把安装目录写进用户 PATH；已存在就不重复加。
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (-not $userPath) { $userPath = "" }
    if (($userPath -split ";") -notcontains $InstallDir) {
        $newPath = if ($userPath.TrimEnd(";")) { "$($userPath.TrimEnd(';'));$InstallDir" } else { $InstallDir }
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        Say "[ok] 已把 $InstallDir 加入用户 PATH（新开终端生效）"
    }

    Ok "已安装: $target"
    Say ""
    Say "用法:"
    Say "  cd <一份单独克隆的仓库>"
    Say "  sift rewrite --mailmap <file> [--force]"
    Say "  sift version"
} finally {
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
