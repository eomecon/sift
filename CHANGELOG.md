# Changelog

本文件记录对外可见的变更。格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
版本号遵循 [SemVer](https://semver.org/lang/zh-CN/)，发版流程见 [`docs/dev/release.md`](docs/dev/release.md)。

## [未发布]

### 新增
- **`sift version`**：输出 `sift <版本>`。版本在链接期由
  `-ldflags -X github.com/eomecon/sift/internal/version.Version=<版本>` 注入，
  `go build` 直接编译时是占位值 `0.0.0-dev`。
- **一键安装脚本**：`scripts/install.sh`（macOS / Linux）和 `scripts/install.ps1`
  （Windows）。下载对应平台的 `sift_<os>_<arch>.tar.gz`，先用 release 的
  `checksums.txt` 校验 sha256，通过才解包安装；支持 `SIFT_VERSION` 指定版本、
  `SIFT_INSTALL_DIR` 指定目录。这一版只走 GitHub Releases。
- **`Makefile`**：`build`（版本从 git tag 注入）、`vet`、`test`、`fmt`、`check`
  （与 CI 同一套门槛）、`snapshot`（本地交叉编译出 `dist/` 和 `checksums.txt`，不发布）、
  `clean`。
- **CI 与发布流程**：`.github/workflows/ci.yml` 在 push main 和 PR 上跑
  build / vet / test / gofmt 以及 Windows 交叉编译；`.github/workflows/release.yml`
  在推 `v*` tag 时交叉编译 darwin/linux/windows × amd64/arm64，产出 tar.gz 与
  `checksums.txt` 并发布 GitHub Release。

### 文档
- README 增加「安装」一节；新增 [`docs/dev/release.md`](docs/dev/release.md) 说明版本号
  规则与发版流程。

## [0.1.0] - 2026-12-15

首个版本：按 mailmap 改写 Git 历史里的作者身份。

### 新增
- **`sift rewrite --mailmap <file>`**：读取一个或多个 mailmap 文件（后面的文件覆盖
  前面的），改写所有提交的 author、committer 以及附注标签的 tagger；文件内容、路径、
  提交说明、分支名、标签名、时间戳和时区都不变。
- **mailmap 语法跟 git-mailmap(5) 一致**：支持只按邮箱、`<proper@email> <commit@email>`、
  以及同时写旧名字和旧邮箱四种写法；同时写了名字和邮箱的行优先于只按邮箱匹配的行。
  `#` 开头的行和空行忽略；映射结果会让名字或邮箱变空时直接报错。
- **默认拒绝不像新克隆的仓库**：只有「没有 remote」或「只有一个 origin、工作区干净、
  没有 stash、本地分支都不超前于上游」才会动手。`--force` 放宽这一条（工作区仍然必须
  干净），不会静默在正式仓库上重写历史。
- **会去掉提交上的 GPG/SSH 签名**：改写后签名必然失效，所以直接删除，而不是留下一个
  验不过的签名。
