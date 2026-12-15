#!/bin/sh
# 安装 sift —— 按 mailmap 改写 Git 历史作者身份的小工具。
#
#   curl -fsSL https://raw.githubusercontent.com/eomecon/sift/main/scripts/install.sh | sh
#   curl -fsSL https://raw.githubusercontent.com/eomecon/sift/main/scripts/install.sh | sh -s -- v0.1.0
#
# 参数:
#   --repo <owner/repo>  从哪个仓库下载（默认 eomecon/sift）
#   <version>            要安装的版本，如 v0.1.0（默认：最新 release）
#
# 环境变量:
#   SIFT_VERSION      要安装的版本（优先于位置参数）
#   SIFT_INSTALL_DIR  二进制目录（默认 /usr/local/bin 可写就用，否则 ~/.local/bin）
#   SIFT_BASE_URL     镜像地址，需同时提供 SIFT_VERSION；该地址下应有
#                     sift_<os>_<arch>.tar.gz 和 checksums.txt
#   SIFT_REPO         owner/repo，从哪里下载（默认 eomecon/sift）
#
# 下载的包会先用 release 的 checksums.txt 校验 sha256，不通过就中止，不会写进安装目录。
# Windows 请用 scripts/install.ps1。
#
# 这一版只支持 GitHub 源：不识别 gitee / gitcode 镜像，也不按地区自动选源。
# 镜像和官网下载地址都还没接入，等接入时再加；当前所有下载都走
# https://github.com/<repo>/releases，因此这里没有 --repo <平台名> 这种参数。
set -eu

repo="${SIFT_REPO:-eomecon/sift}"
version=""
while [ $# -gt 0 ]; do
    case "$1" in
        --repo)
            [ $# -ge 2 ] || { echo "error: --repo 需要一个参数" >&2; exit 1; }
            repo="$2"
            shift 2
            ;;
        --repo=*)
            repo="${1#--repo=}"
            shift
            ;;
        -*)
            echo "error: 未知选项: $1" >&2
            exit 1
            ;;
        *)
            version="$1"
            shift
            ;;
    esac
done

version=${SIFT_VERSION:-$version}
base=${SIFT_BASE_URL:-}
install_dir=${SIFT_INSTALL_DIR:-}

say() { printf '%s\n' "$*"; }
ok()  { printf '[ok] %s\n' "$*"; }
err() { printf 'sift: %s\n' "$*" >&2; }
die() { err "$*"; exit 1; }

command -v curl >/dev/null 2>&1 || die "需要 curl"

case $(uname -s) in
Darwin) os=darwin ;;
Linux) os=linux ;;
MINGW* | MSYS* | CYGWIN*)
  die "Windows 请用 PowerShell 安装：irm https://raw.githubusercontent.com/eomecon/sift/main/scripts/install.ps1 | iex" ;;
*) die "不支持的系统: $(uname -s)（支持 macOS / Linux；Windows 用 install.ps1）" ;;
esac

case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) die "不支持的架构: $(uname -m)（支持 amd64 / arm64）" ;;
esac

if [ -z "$version" ]; then
    [ -z "$base" ] || die "SIFT_BASE_URL 需要同时给 SIFT_VERSION"
    # /releases/latest 会重定向到带 tag 的地址，取最后的 tag 名即可，
    # 不调 API，也就不会撞未认证的限流。
    version=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest" | sed -n 's#.*/tag/##p')
    [ -n "$version" ] || die "没有找到 $repo 的 release；请显式给版本，例如 sh -s -- v0.1.0"
fi

version=${version#v}
[ -n "$version" ] || die "版本号为空"
case $version in
[0-9]*) ;;
*) die "无效的版本号: $version" ;;
esac

if [ -z "$base" ]; then
    base="https://github.com/$repo/releases/download/v$version"
fi

asset="sift_${os}_${arch}.tar.gz"

say "==> 安装 sift（${os}/${arch}, v${version}）"
say "    ${base}/${asset}"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/sift-install.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

curl -fsSL --retry 3 -o "$tmp/$asset" "$base/$asset" || die "下载失败: $base/$asset"
curl -fsSL --retry 3 -o "$tmp/checksums.txt" "$base/checksums.txt" || die "下载校验和失败: $base/checksums.txt"

# 先校验再解包：包不完整或被替换时，宁可失败也不把坏二进制装进去。
if command -v sha256sum >/dev/null 2>&1; then
    line=$(grep " $asset\$" "$tmp/checksums.txt" || true)
    [ -n "$line" ] || die "checksums.txt 里没有 $asset，已中止安装"
    (cd "$tmp" && printf '%s\n' "$line" | sha256sum -c - >/dev/null) || die "校验和不匹配：下载的包与 release 不一致，已中止安装"
elif command -v shasum >/dev/null 2>&1; then
    expected=$(grep " $asset\$" "$tmp/checksums.txt" | awk '{print $1}')
    [ -n "$expected" ] || die "checksums.txt 里没有 $asset，已中止安装"
    got=$(shasum -a 256 "$tmp/$asset" | awk '{print $1}')
    [ "$expected" = "$got" ] || die "校验和不匹配：下载的包与 release 不一致，已中止安装"
else
    die "没有 sha256sum / shasum，无法校验下载的包，已中止安装"
fi
ok "校验和通过"

tar -xzf "$tmp/$asset" -C "$tmp" || die "解压失败: $asset"
[ -f "$tmp/sift" ] || die "压缩包里没有 sift"

# 普通用户装到 ~/.local/bin，避免为了一个单文件工具去要 sudo。
if [ -z "$install_dir" ]; then
    if [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
        install_dir=/usr/local/bin
    else
        install_dir=$HOME/.local/bin
    fi
fi
mkdir -p "$install_dir" || die "无法创建 $install_dir"

if command -v install >/dev/null 2>&1; then
    install -m 0755 "$tmp/sift" "$install_dir/sift" || die "无法写入 $install_dir/sift"
else
    cp "$tmp/sift" "$install_dir/sift" || die "无法写入 $install_dir/sift"
    chmod 0755 "$install_dir/sift" || die "无法 chmod $install_dir/sift"
fi
ok "已安装: $install_dir/sift"
"$install_dir/sift" version >/dev/null 2>&1 && ok "版本: $("$install_dir/sift" version)"

case :$PATH: in
*:$install_dir:*) ;;
*)
    say ""
    say "[!] $install_dir 不在 PATH 中，把下面一行加到 ~/.zshrc 或 ~/.bashrc："
    # 这一行是给人复制粘贴的，$PATH 要保持字面量，不能被 shell 展开。
    # shellcheck disable=SC2016
    say "    export PATH=\"$install_dir:\$PATH\""
    ;;
esac

say ""
say "安装完成，用法："
say ""
say "    cd <一份单独克隆的仓库>"
say "    sift rewrite --mailmap <file> [--force]"
say "    sift version"
say ""
say "改写会重写历史，旧提交哈希全部失效；建议先单独克隆一份再跑。"
say "详见 https://github.com/$repo#readme"
