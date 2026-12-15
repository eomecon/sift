package stream

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ident is one author/committer/tagger identity line without its keyword.
type ident struct {
	Name  string // name as fast-import would read it literally
	Email string
	When  string // "<seconds> <timezone>", kept byte for byte
	// Decoded is the name after undoing C-style quoting, when Name looks like
	// a quoted string. It is used as a second matching candidate.
	Decoded string
}

// parseIdent parses `Name <email> <seconds> <timezone>` as written by
// git fast-export. Names are literal bytes there, but a name that happens to
// be a well-formed C string literal also yields a decoded candidate.
func parseIdent(s string) (ident, error) {
	gt := strings.LastIndexByte(s, '>')
	if gt < 0 {
		return ident{}, errors.New("缺少 '>'")
	}
	lt := strings.LastIndexByte(s[:gt], '<')
	if lt < 0 {
		return ident{}, errors.New("缺少 '<'")
	}
	when := strings.TrimLeft(s[gt+1:], " ")
	if err := checkWhen(when); err != nil {
		return ident{}, err
	}
	name := strings.TrimSuffix(s[:lt], " ")
	return ident{Name: name, Email: s[lt+1 : gt], When: when, Decoded: decodeCString(name)}, nil
}

func checkWhen(when string) error {
	fields := strings.Fields(when)
	if len(fields) != 2 {
		return fmt.Errorf("时间戳格式不对: %q", when)
	}
	if _, err := strconv.ParseInt(fields[0], 10, 64); err != nil {
		return fmt.Errorf("时间戳格式不对: %q", when)
	}
	return nil
}

// decodeCString decodes s when it is exactly one C-style quoted string. It
// returns "" otherwise, which is also the value for a name that is empty.
func decodeCString(s string) string {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return ""
	}
	var b strings.Builder
	for i := 1; i < len(s)-1; i++ {
		c := s[i]
		if c == '"' {
			return ""
		}
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		i++
		if i >= len(s)-1 {
			return ""
		}
		switch s[i] {
		case 'a':
			b.WriteByte('\a')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'v':
			b.WriteByte('\v')
		case '\\':
			b.WriteByte('\\')
		case '"':
			b.WriteByte('"')
		case '0', '1', '2', '3', '4', '5', '6', '7':
			if i+2 >= len(s)-1 {
				return ""
			}
			v, err := strconv.ParseUint(s[i:i+3], 8, 8)
			if err != nil {
				return ""
			}
			b.WriteByte(byte(v))
			i += 2
		default:
			return ""
		}
	}
	return b.String()
}

// String renders the identity in a form git fast-import reads back as-is.
func (id ident) String() string {
	if id.Name == "" {
		return "<" + id.Email + "> " + id.When
	}
	return id.Name + " <" + id.Email + "> " + id.When
}

// writable reports whether the identity can go into a fast-import stream.
// Names and emails may not contain the delimiters or a newline.
func (id ident) writable() bool {
	bad := func(s string) bool {
		return strings.ContainsAny(s, "<>\n")
	}
	return !bad(id.Name) && !bad(id.Email)
}
