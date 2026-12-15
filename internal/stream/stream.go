// Package stream parses and rewrites a git fast-export stream.
//
// The stream is handled structurally: "data <n>" and "data <<END" payloads are
// copied by byte count, so binary blobs and commit messages are never
// reinterpreted. Only author, committer and tagger identity lines in record
// headers are candidates for rewriting.
package stream

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/eomecon/sift/internal/mailmap"
)

type recordKind int

const (
	recordNone recordKind = iota
	recordCommit
	recordTag
)

// Rewrite copies a fast-export stream from r to w, applying mailmap mappings
// to author/committer/tagger identities and dropping commit signatures. It
// returns the number of identity lines that changed.
func Rewrite(r io.Reader, w io.Writer, mm *mailmap.Mailmap) (int, error) {
	in := newLineReader(r)
	out := bufio.NewWriterSize(w, 64*1024)

	rewritten := 0
	mode := recordNone
	for {
		line, err := in.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return rewritten, err
		}

		if isDataCommand(line) {
			// A blob's payload or a record's commit message: never parse it.
			if err := copyData(in, out, line); err != nil {
				return rewritten, err
			}
			mode = recordNone
			continue
		}

		if mode != recordNone {
			if isSignatureHeader(line) {
				if err := skipSignature(in); err != nil {
					return rewritten, err
				}
				continue
			}
			if kind := identKind(mode, line); kind != "" {
				n, err := writeIdent(out, kind, line, mm)
				if err != nil {
					return rewritten, err
				}
				rewritten += n
				continue
			}
		}

		switch {
		case strings.HasPrefix(line, "commit "):
			mode = recordCommit
		case strings.HasPrefix(line, "tag "):
			mode = recordTag
		}

		if err := writeLine(out, line); err != nil {
			return rewritten, err
		}
	}
	if err := out.Flush(); err != nil {
		return rewritten, err
	}
	return rewritten, nil
}

func identKind(mode recordKind, line string) string {
	switch {
	case mode == recordCommit && strings.HasPrefix(line, "author "):
		return "author"
	case mode == recordCommit && strings.HasPrefix(line, "committer "):
		return "committer"
	case mode == recordTag && strings.HasPrefix(line, "tagger "):
		return "tagger"
	}
	return ""
}

func isSignatureHeader(line string) bool {
	return strings.HasPrefix(line, "gpgsig ") || line == "gpgsig" ||
		strings.HasPrefix(line, "gpgsig-sha256 ") || line == "gpgsig-sha256"
}

// isDataCommand reports whether line starts a data command. A file path such
// as "data.txt" must not be mistaken for one.
func isDataCommand(line string) bool {
	if line == "data" {
		return true
	}
	rest, ok := strings.CutPrefix(line, "data ")
	if !ok {
		return false
	}
	return strings.HasPrefix(rest, "<<") || (rest != "" && rest[0] >= '0' && rest[0] <= '9')
}

// skipSignature drops a signature header (already consumed) together with its
// continuation lines, which start with a space.
func skipSignature(in *lineReader) error {
	for {
		line, err := in.next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if line == "" || line[0] != ' ' {
			in.unread(line)
			return nil
		}
	}
}

// copyData writes a data command and its payload verbatim.
func copyData(in *lineReader, out *bufio.Writer, header string) error {
	rest := strings.TrimLeft(strings.TrimPrefix(header, "data"), " ")
	if delim, ok := strings.CutPrefix(rest, "<<"); ok {
		if delim == "" {
			return fmt.Errorf("data << 缺少结束标记")
		}
		if err := writeLine(out, header); err != nil {
			return err
		}
		for {
			line, err := in.next()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return fmt.Errorf("data <<%s 没有结束标记", delim)
				}
				return err
			}
			if err := writeLine(out, line); err != nil {
				return err
			}
			if line == delim {
				return nil
			}
		}
	}

	n, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || n < 0 {
		return fmt.Errorf("无法解析 data 长度: %q", header)
	}
	if err := writeLine(out, header); err != nil {
		return err
	}
	if _, err := io.CopyN(out, in.r, n); err != nil {
		return fmt.Errorf("读取 data 内容失败: %w", err)
	}
	return nil
}

// writeIdent rewrites one identity line when a mapping matches and reports
// whether it did.
func writeIdent(out *bufio.Writer, kind, line string, mm *mailmap.Mailmap) (int, error) {
	ident, err := parseIdent(strings.TrimPrefix(line, kind+" "))
	if err != nil {
		// Keep identities we cannot parse exactly as they were.
		return 0, writeLine(out, line)
	}
	name, email, replacedName, ok := lookupIdent(mm, ident)
	if !ok {
		return 0, writeLine(out, line)
	}
	if replacedName {
		ident.Name = name
	} else {
		// Keep the name bytes exactly as exported, quotes and all.
		name = ident.Name
	}
	ident.Email = email
	if !ident.writable() {
		return 0, fmt.Errorf("%s 的名字或邮箱含有 fast-import 不接受的字符（'<'、'>' 或换行）", kind)
	}
	return 1, writeLine(out, kind+" "+ident.String())
}

// lookupIdent tries the literal name first, then its decoded form, so a
// mapping can name either spelling. replacedName is false when the mapping
// leaves the name as it was.
func lookupIdent(mm *mailmap.Mailmap, id ident) (name, email string, replacedName, ok bool) {
	if name, email, ok := mm.Lookup(id.Name, id.Email); ok {
		return name, email, name != id.Name, true
	}
	if id.Decoded != "" {
		if name, email, ok := mm.Lookup(id.Decoded, id.Email); ok {
			return name, email, name != id.Decoded, true
		}
	}
	return "", "", false, false
}

type lineReader struct {
	r      *bufio.Reader
	line   string
	hasBuf bool
}

func newLineReader(r io.Reader) *lineReader {
	return &lineReader{r: bufio.NewReaderSize(r, 64*1024)}
}

func (lr *lineReader) next() (string, error) {
	if lr.hasBuf {
		lr.hasBuf = false
		return lr.line, nil
	}
	line, err := lr.r.ReadBytes('\n')
	if len(line) == 0 {
		return "", err
	}
	if line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}
	return string(line), nil
}

func (lr *lineReader) unread(line string) {
	lr.line = line
	lr.hasBuf = true
}

func writeLine(w *bufio.Writer, line string) error {
	if _, err := w.WriteString(line); err != nil {
		return err
	}
	return w.WriteByte('\n')
}
