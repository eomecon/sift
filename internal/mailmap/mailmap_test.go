package mailmap

import "testing"

func TestLookupForms(t *testing.T) {
	m := New()
	err := m.Parse(`
# 四种写法
Proper Name <commit@example.com>
<proper2@example.com> <commit2@example.com>
Proper Three <proper3@example.com> <commit3@example.com>
Proper Four <proper4@example.com> Commit Four <commit4@example.com>
`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	tests := []struct {
		name, email string
		wantName    string
		wantEmail   string
		wantOK      bool
	}{
		{"Anyone", "commit@example.com", "Proper Name", "commit@example.com", true},
		{"Anyone", "commit2@example.com", "Anyone", "proper2@example.com", true},
		{"Anyone", "commit3@example.com", "Proper Three", "proper3@example.com", true},
		{"Commit Four", "commit4@example.com", "Proper Four", "proper4@example.com", true},
		// A line with both names only matches the exact old name.
		{"Someone Else", "commit4@example.com", "Someone Else", "commit4@example.com", false},
		{"Anyone", "nobody@example.com", "Anyone", "nobody@example.com", false},
	}
	for _, tt := range tests {
		gotName, gotEmail, ok := m.Lookup(tt.name, tt.email)
		if gotName != tt.wantName || gotEmail != tt.wantEmail || ok != tt.wantOK {
			t.Errorf("Lookup(%q, %q) = (%q, %q, %v), want (%q, %q, %v)",
				tt.name, tt.email, gotName, gotEmail, ok, tt.wantName, tt.wantEmail, tt.wantOK)
		}
	}
}

func TestLookupExactBeatsEmail(t *testing.T) {
	m := New()
	if err := m.Parse(`Email Only <email@example.com> <shared@example.com>
Exact Only <exact@example.com> Old Name <shared@example.com>
`); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if name, email, _ := m.Lookup("Old Name", "shared@example.com"); name != "Exact Only" || email != "exact@example.com" {
		t.Errorf("exact mapping should win, got %q <%s>", name, email)
	}
	// The email-only line still applies to other names.
	if name, email, _ := m.Lookup("Other", "shared@example.com"); name != "Email Only" || email != "email@example.com" {
		t.Errorf("email mapping should apply, got %q <%s>", name, email)
	}
}

func TestLookupLaterLineWins(t *testing.T) {
	m := New()
	if err := m.Parse(`First <first@example.com> <old@example.com>
Second <second@example.com> <old@example.com>
`); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if name, email, _ := m.Lookup("X", "old@example.com"); name != "Second" || email != "second@example.com" {
		t.Errorf("later line should win, got %q <%s>", name, email)
	}

	m = New()
	if err := m.Parse(`First <first@example.com> Old <old@example.com>
Second <second@example.com> Old <old@example.com>
`); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if name, email, _ := m.Lookup("Old", "old@example.com"); name != "Second" || email != "second@example.com" {
		t.Errorf("later line should win for exact mapping, got %q <%s>", name, email)
	}
}

func TestLookupIgnoresCase(t *testing.T) {
	m := New()
	if err := m.Parse(`New Name <new@example.com> Old Name <old@example.com>
`); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if name, _, ok := m.Lookup("OLD NAME", "OLD@EXAMPLE.COM"); !ok || name != "New Name" {
		t.Errorf("lookup should be case-insensitive, got %q ok=%v", name, ok)
	}
}

func TestLoadMultipleFiles(t *testing.T) {
	dir := t.TempDir()
	a := dir + "/a.mailmap"
	b := dir + "/b.mailmap"
	writeFile(t, a, "First <first@example.com> <old@example.com>\n")
	writeFile(t, b, "Second <second@example.com> <old@example.com>\n")

	m, err := Load([]string{a, b})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if name, _, _ := m.Lookup("X", "old@example.com"); name != "Second" {
		t.Errorf("later file should win, got %q", name)
	}
}

func TestParseRejectsEmptyResult(t *testing.T) {
	cases := []string{
		"<only@example.com>\n",
		"Name <> <old@example.com>\n",
		"Name <proper@example.com> <>\n",
	}
	for _, c := range cases {
		m := New()
		if err := m.Parse(c); err == nil {
			t.Errorf("Parse(%q) should fail", c)
		}
	}
}

func TestParseIgnoresCommentsAndBlanks(t *testing.T) {
	m := New()
	if err := m.Parse("# comment\n\n   \nName <e@example.com>\n"); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, _, ok := m.Lookup("X", "e@example.com"); !ok {
		t.Error("mapping should be present")
	}
}
