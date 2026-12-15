# sift

按 mailmap 改写 Git 历史里的作者身份。只做这一件事。

## 安装

macOS / Linux：

```sh
curl -fsSL https://raw.githubusercontent.com/eomecon/sift/main/scripts/install.sh | sh
```

Windows（PowerShell）：

```powershell
irm https://raw.githubusercontent.com/eomecon/sift/main/scripts/install.ps1 | iex
```

脚本下载对应平台的压缩包，先用 release 的 `checksums.txt` 校验 sha256，通过才解包安装。Unix 默认装到 `/usr/local/bin`（不可写时退到 `~/.local/bin`），Windows 默认装到 `%LOCALAPPDATA%\sift\bin` 并写进用户 PATH。

指定版本：

```sh
# Unix
curl -fsSL https://raw.githubusercontent.com/eomecon/sift/main/scripts/install.sh | sh -s -- v0.1.0
# 也可以用环境变量：SIFT_VERSION=v0.1.0；换目录用 SIFT_INSTALL_DIR
```

```powershell
# Windows
$env:SIFT_VERSION = "v0.1.0"; irm https://raw.githubusercontent.com/eomecon/sift/main/scripts/install.ps1 | iex
```

用 Go 从源码安装（版本号是占位值 `0.0.0-dev`，因为 `go install` 不做 ldflags 注入）：

```sh
go install github.com/eomecon/sift@latest
```

> 安装地址目前指向 GitHub raw。官网 `eomecon.com` 的安装页和下载镜像还没接上，接上之后会换成官网地址。

## 先克隆一份再跑

改写会重写历史，旧提交哈希全部失效。请先单独克隆一份，在克隆里跑：

```sh
git clone <url> sift-work
cd sift-work
sift rewrite --mailmap .mailmap
```

不加 `--force` 时，只有「没有 remote」或「只有一个 origin、工作区干净、没有 stash、本地分支都不超前于上游」才会动手。否则会拒绝，并提示你先克隆一份或加 `--force`。`--force` 只放宽这一条，工作区不干净（有未提交或已暂存的修改）时仍然拒绝。

## 用法

```sh
sift rewrite --mailmap <file> [--mailmap <file> ...] [--force]
```

`--mailmap` 可重复，至少一个；后面的文件覆盖前面的文件。

## mailmap 写法

跟 git-mailmap(5) 一致：

```
Proper Name <commit@email>
<proper@email> <commit@email>
Proper Name <proper@email> <commit@email>
Proper Name <proper@email> Commit Name <commit@email>
```

同时写了旧名字和旧邮箱的行，优先于只按邮箱匹配的行；同一级别命中多条时，后面的行覆盖前面的行。`#` 开头的行和空行忽略。映射后的名字或邮箱如果会变成空字符串，直接报错退出。

## 会改什么

- 提交的 author、committer
- 附注标签的 tagger

不改：文件内容、路径、提交说明、分支名、标签名。时间戳和时区原样保留。

## 注意

- 提交上的 GPG/SSH 签名（`gpgsig`、`gpgsig-sha256`）会被去掉，因为改写后签名一定失效。
- 历史只在本地改写，推送到远端需要你自己 `force push`。
- 当前不做路径过滤，不改文件内容，也不改提交说明。
