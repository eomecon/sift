package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/eomecon/sift/internal/rewrite"
	"github.com/eomecon/sift/internal/version"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "sift: "+err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage(os.Stderr)
		return fmt.Errorf("缺少子命令")
	}
	switch args[0] {
	case "rewrite":
		return runRewrite(args[1:])
	case "version":
		fmt.Println("sift " + version.Version)
		return nil
	case "-h", "--help", "help":
		usage(os.Stdout)
		return nil
	default:
		usage(os.Stderr)
		return fmt.Errorf("未知子命令 %q", args[0])
	}
}

func runRewrite(args []string) error {
	fs := flag.NewFlagSet("rewrite", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var mailmaps stringList
	fs.Var(&mailmaps, "mailmap", "mailmap 文件（可重复，至少一个）")
	force := fs.Bool("force", false, "即使仓库不像一份新克隆也继续")
	fs.Usage = func() { usage(os.Stderr) }
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("多余的参数: %v", fs.Args())
	}
	if len(mailmaps) == 0 {
		return fmt.Errorf("至少需要一个 --mailmap <file>")
	}
	opts := rewrite.Options{
		Mailmaps: mailmaps,
		Force:    *force,
		Stderr:   os.Stderr,
	}
	return rewrite.Run(".", opts)
}

func usage(w *os.File) {
	fmt.Fprint(w, `sift - 按 mailmap 改写 Git 历史的作者身份

用法:
  sift rewrite --mailmap <file> [--mailmap <file> ...] [--force]
  sift version

改写提交的 author、committer 和附注标签的 tagger，其余内容不变。
会重写历史，旧提交哈希失效。建议先单独克隆一份再运行。
`)
}

type stringList []string

func (s *stringList) String() string { return fmt.Sprint([]string(*s)) }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}
