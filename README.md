# sift

按 mailmap 改写 Git 历史里的作者身份。只做这一件事。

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
