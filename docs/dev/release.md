# 发布

sift 是单二进制、没有第三方依赖，发版比一般项目简单：交叉编译出几个压缩包，打个
tag，剩下的交给 GitHub Actions。本文说明版本号怎么定、一次发布要动哪些地方，以及
怎么在本地把发布链路先跑一遍。

## 版本号

三段式 `MAJOR.MINOR.PATCH`（如 `v0.1.0`），遵循 [SemVer](https://semver.org/lang/zh-CN/)。
tag 带前导 `v`，`sift version` 输出不带（`v0.1.0` → `0.1.0`）。

| 段 | 什么时候动 | 例子 |
|---|---|---|
| MAJOR | 不兼容的改动：例如 mailmap 语义变了、命令参数不再兼容 | `0.x.x` → `1.0.0` |
| MINOR | 新增用户可见的能力：新的子命令、新的 mailmap 匹配方式 | `0.1.0` → `0.2.0` |
| PATCH | 修复：原来给错结果的地方现在给对 | `0.1.0` → `0.1.1` |

判断顺序自上而下，一次发布只进一段。只动了构建段的东西（CI、文档、测试、重构）
默认不发版本，攒进下一个有功能或修复的版本。

`0.1.0` 之前的 `0.x` 视为未稳定：接口可以变，破坏性变更走 MINOR。

## 发布流程

CHANGELOG 条目在**功能 PR 里**就写好，放进 `[未发布]` 段。发版这一步只做改名：

```bash
# 1) 把 CHANGELOG.md 的 [未发布] 改名成新版本段并加日期
#    ## [未发布]  →  ## [0.1.0] - 2026-12-15
git add CHANGELOG.md
git commit -m "chore(release): v0.1.0"

# 2) 打附注 tag 并推送；tag 会触发 .github/workflows/release.yml
git tag -a v0.1.0 -m "v0.1.0: <一句话主题>"
git push origin main
git push origin v0.1.0

# 3) 等 Actions 跑完，检查 release 和制品
gh run watch
gh release view v0.1.0 --json assets --jq '.assets[].name'
```

发版前确认 `[未发布]` 里的条目确实都该进这一版；不值得单独成版的改动应该继续留在
`[未发布]` 里。

## 制品

release workflow 交叉编译 darwin/linux/windows × amd64/arm64，产出：

```
sift_darwin_amd64.tar.gz
sift_darwin_arm64.tar.gz
sift_linux_amd64.tar.gz
sift_linux_arm64.tar.gz
sift_windows_amd64.tar.gz
sift_windows_arm64.tar.gz
checksums.txt
```

Unix 包里是 `sift`，Windows 包里是 `sift.exe`。版本号通过
`-ldflags "-X github.com/eomecon/sift/internal/version.Version=<tag 去掉 v>"` 注入，
`sift version` 的输出应与 tag 一致。

## 本地自测

打 tag 之前先本地走一遍，产物和 workflow 完全一致：

```bash
make check       # build / vet / test / gofmt，和 CI 同一套门槛
make snapshot    # 六个 tar.gz + checksums.txt 到 dist/
cd dist && sha256sum -c checksums.txt
tar tzf sift_linux_amd64.tar.gz    # 应该是 sift
tar tzf sift_windows_amd64.tar.gz  # 应该是 sift.exe
```

再用 `dist/` 当下载源，把安装脚本也跑一遍——校验和、解包、落盘、PATH 提示都在这一步
验证，不用等真的发布：

```bash
# 起一个本地服务器冒充 release 下载地址
(cd dist && python3 -m http.server 8765) &

SIFT_VERSION=v0.1.0 \
SIFT_BASE_URL=http://127.0.0.1:8765 \
SIFT_INSTALL_DIR=/tmp/sift-verify \
sh scripts/install.sh

/tmp/sift-verify/sift version    # 应输出 sift 0.1.0
kill %1
```

`SIFT_BASE_URL` 要求同时给 `SIFT_VERSION`（它直接拼 `$SIFT_BASE_URL/sift_<os>_<arch>.tar.gz`
和 `$SIFT_BASE_URL/checksums.txt`）。正式发布后，也可以不带 `SIFT_BASE_URL`，直接让脚本
从 GitHub 下载指定版本：

```bash
SIFT_VERSION=v0.1.0 SIFT_INSTALL_DIR=/tmp/sift-verify sh scripts/install.sh
```

安装脚本的语法检查：`sh -n scripts/install.sh`。装了 `shellcheck` 的话再跑
`shellcheck scripts/install.sh`。

## 尚未接入

- **gitee / gitcode 镜像**：安装脚本只走 GitHub Releases，没有按地区自动选源。
- **官网安装地址**：README 和脚本头注释里用的是 `raw.githubusercontent.com` 形式，
  官网 `eomecon.com` 的安装页还没接。接上之后要把 README、脚本注释、release 正文里
  的地址统一换成官网地址。
- **官网脚本同步**：`scripts/install.sh` / `install.ps1` 目前只在本仓维护，没有同步到
  其它仓的步骤。

这三项都还没有实现，发版时不需要管。
