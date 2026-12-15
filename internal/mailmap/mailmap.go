// Package mailmap parses git mailmap files and applies identity mappings.
package mailmap

import (
	"fmt"
	"os"
	"strings"
)

// Entry is one parsed mailmap mapping.
//
// An empty ProperName or ProperEmail means "keep the existing value", which
// covers the one-email and the <proper@email> <commit@email> forms.
type Entry struct {
	ProperName  string
	ProperEmail string
	OldName     string
	OldEmail    string
}

// Mailmap is a set of mappings.
//
// Mappings that name both the old name and the old email ("exact" mappings)
// take precedence over mappings that only name the old email.
type Mailmap struct {
	byBoth  map[string]Entry
	byEmail map[string]Entry
}

// New returns an empty Mailmap.
func New() *Mailmap {
	return &Mailmap{
		byBoth:  make(map[string]Entry),
		byEmail: make(map[string]Entry),
	}
}

// Load reads the given mailmap files in order and merges their mappings.
func Load(paths []string) (*Mailmap, error) {
	m := New()
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取 mailmap 失败: %w", err)
		}
		if err := m.Parse(string(data)); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return m, nil
}

// Parse adds the mappings in text to m.
func (m *Mailmap) Parse(text string) error {
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		entry, ok, err := parseLine(line)
		if err != nil {
			return fmt.Errorf("第 %d 行: %w", i+1, err)
		}
		if ok {
			m.Add(entry)
		}
	}
	return nil
}

// Add records one mapping. A later mapping for the same old identity replaces
// an earlier one.
func (m *Mailmap) Add(e Entry) {
	if e.OldName != "" {
		m.byBoth[lookupKey(e.OldName, e.OldEmail)] = e
		return
	}
	m.byEmail[strings.ToLower(e.OldEmail)] = e
}

// Lookup returns the mapped name and email for an identity. The boolean is
// false when no mapping applies.
func (m *Mailmap) Lookup(name, email string) (string, string, bool) {
	if name != "" {
		if e, ok := m.byBoth[lookupKey(name, email)]; ok {
			n, addr := e.apply(name, email)
			return n, addr, true
		}
	}
	if e, ok := m.byEmail[strings.ToLower(email)]; ok {
		n, addr := e.apply(name, email)
		return n, addr, true
	}
	return name, email, false
}

func (e Entry) apply(name, email string) (string, string) {
	if e.ProperName != "" {
		name = e.ProperName
	}
	if e.ProperEmail != "" {
		email = e.ProperEmail
	}
	return name, email
}

func lookupKey(name, email string) string {
	return strings.ToLower(name) + "\x00" + strings.ToLower(email)
}

type nameAndEmail struct {
	name  string
	email string
}

// parseLine parses the four forms of git-mailmap(5):
//
//	Proper Name <commit@email>
//	<proper@email> <commit@email>
//	Proper Name <proper@email> <commit@email>
//	Proper Name <proper@email> Commit Name <commit@email>
//
// It returns ok=false for lines that carry no mapping.
func parseLine(line string) (Entry, bool, error) {
	pairs, err := splitPairs(line)
	if err != nil {
		return Entry{}, false, err
	}
	switch len(pairs) {
	case 0:
		return Entry{}, false, nil
	case 1:
		p := pairs[0]
		if p.email == "" {
			return Entry{}, false, fmt.Errorf("邮箱为空")
		}
		if p.name == "" {
			// Without a proper name this line would erase the name.
			return Entry{}, false, fmt.Errorf("<%s> 缺少名字，改写后名字会变成空字符串", p.email)
		}
		return Entry{ProperName: p.name, OldEmail: p.email}, true, nil
	case 2:
		proper, old := pairs[0], pairs[1]
		if proper.email == "" || old.email == "" {
			return Entry{}, false, fmt.Errorf("邮箱为空，改写后邮箱会变成空字符串")
		}
		return Entry{
			ProperName:  proper.name,
			ProperEmail: proper.email,
			OldName:     old.name,
			OldEmail:    old.email,
		}, true, nil
	default:
		return Entry{}, false, fmt.Errorf("一行里出现了 %d 个邮箱，最多只能是两个", len(pairs))
	}
}

// splitPairs splits a mailmap line into "<name> <email>" pairs in order. Text
// before the first '<' belongs to the first pair; text after the last '>' is
// ignored, as git does.
func splitPairs(line string) ([]nameAndEmail, error) {
	var pairs []nameAndEmail
	rest := line
	for {
		lt := strings.IndexByte(rest, '<')
		if lt < 0 {
			break
		}
		gt := strings.IndexByte(rest[lt:], '>')
		if gt < 0 {
			return nil, fmt.Errorf("邮箱缺少 '>': %q", rest[lt:])
		}
		gt += lt
		pairs = append(pairs, nameAndEmail{
			name:  strings.TrimSpace(rest[:lt]),
			email: rest[lt+1 : gt],
		})
		rest = rest[gt+1:]
	}
	return pairs, nil
}
