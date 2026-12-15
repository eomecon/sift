package stream

import (
	"bytes"
	"strings"
	"testing"

	"github.com/eomecon/sift/internal/mailmap"
)

func testMailmap(t *testing.T) *mailmap.Mailmap {
	t.Helper()
	m := mailmap.New()
	if err := m.Parse("New Name <new@example.com> Old Name <old@example.com>\n"); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return m
}

func rewrite(t *testing.T, in string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	n, err := Rewrite(strings.NewReader(in), &out, testMailmap(t))
	if err != nil {
		t.Fatalf("Rewrite: %v", err)
	}
	return out.String(), n
}

func TestRewriteIdentities(t *testing.T) {
	in := `commit refs/heads/main
mark :1
author Old Name <old@example.com> 1700000000 +0800
committer Other <other@example.com> 1700000000 -0500
data 5
hello
M 100644 :1 f

tag v1
from :1
tagger Old Name <old@example.com> 1700000100 +0000
data 3
msg
`
	want := `commit refs/heads/main
mark :1
author New Name <new@example.com> 1700000000 +0800
committer Other <other@example.com> 1700000000 -0500
data 5
hello
M 100644 :1 f

tag v1
from :1
tagger New Name <new@example.com> 1700000100 +0000
data 3
msg
`
	got, n := rewrite(t, in)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if n != 2 {
		t.Errorf("rewritten = %d, want 2", n)
	}
}

// Data payloads must be copied by byte count: neither a blob nor a commit
// message may be touched, even when it contains lines that look like headers.
func TestRewriteLeavesDataUntouched(t *testing.T) {
	payload := "author Old Name <old@example.com> 1 +0000\n\ntagger Old Name <old@example.com> 2 +0000\n"
	in := "blob\nmark :1\ndata " + itoa(len(payload)) + "\n" + payload +
		"commit refs/heads/main\nmark :2\nauthor Old Name <old@example.com> 1 +0000\ncommitter Old Name <old@example.com> 1 +0000\ndata " +
		itoa(len(payload)) + "\n" + payload
	got, n := rewrite(t, in)
	wantBlob := "blob\nmark :1\ndata " + itoa(len(payload)) + "\n" + payload
	wantMsg := "data " + itoa(len(payload)) + "\n" + payload
	if !strings.HasPrefix(got, wantBlob) {
		t.Errorf("blob payload changed:\n%q", got)
	}
	if !strings.HasSuffix(got, wantMsg) {
		t.Errorf("commit message changed:\n%q", got)
	}
	if n != 2 {
		t.Errorf("rewritten = %d, want 2", n)
	}
}

func TestRewriteBinaryData(t *testing.T) {
	payload := "a\x00b\xff\ncd"
	in := "blob\nmark :1\ndata " + itoa(len(payload)) + "\n" + payload
	got, _ := rewrite(t, in)
	if got != in {
		t.Errorf("binary blob changed:\n%q\n%q", got, in)
	}
}

func TestRewriteDataDelimiterForm(t *testing.T) {
	in := `commit refs/heads/main
mark :1
author Old Name <old@example.com> 1 +0000
committer Old Name <old@example.com> 1 +0000
data <<END
author Old Name <old@example.com> 1 +0000
END
`
	want := `commit refs/heads/main
mark :1
author New Name <new@example.com> 1 +0000
committer New Name <new@example.com> 1 +0000
data <<END
author Old Name <old@example.com> 1 +0000
END
`
	if got, _ := rewrite(t, in); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRewriteDropsSignatures(t *testing.T) {
	cont := " \n" // signature continuation lines start with a space
	in := "commit refs/heads/main\n" +
		"mark :1\n" +
		"author Old Name <old@example.com> 1 +0000\n" +
		"committer Old Name <old@example.com> 1 +0000\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n" + cont +
		" iQEzBAABCAAdFiEE\n" +
		" -----END PGP SIGNATURE-----\n" +
		"gpgsig-sha256 -----BEGIN SSH SIGNATURE-----\n" +
		" abc\n" +
		" -----END SSH SIGNATURE-----\n" +
		"data 2\n" +
		"hi\n"
	want := "commit refs/heads/main\n" +
		"mark :1\n" +
		"author New Name <new@example.com> 1 +0000\n" +
		"committer New Name <new@example.com> 1 +0000\n" +
		"data 2\n" +
		"hi\n"
	if got, _ := rewrite(t, in); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRewriteQuotedNames(t *testing.T) {
	m := mailmap.New()
	// A mapping may name the identity either literally or decoded.
	if err := m.Parse("New Name <new@example.com> Old \"Name\" <old@example.com>\n"); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	in := "commit refs/heads/main\nauthor \"Old \\\"Name\\\"\" <old@example.com> 1 +0000\ncommitter C <c@e> 1 +0000\ndata 2\nhi\n"
	var out bytes.Buffer
	if _, err := Rewrite(strings.NewReader(in), &out, m); err != nil {
		t.Fatalf("Rewrite: %v", err)
	}
	want := "commit refs/heads/main\nauthor New Name <new@example.com> 1 +0000\ncommitter C <c@e> 1 +0000\ndata 2\nhi\n"
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}

	// Only the email changes: the name bytes stay exactly as exported.
	m = mailmap.New()
	if err := m.Parse("<new@example.com> <old@example.com>\n"); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	out.Reset()
	if _, err := Rewrite(strings.NewReader(in), &out, m); err != nil {
		t.Fatalf("Rewrite: %v", err)
	}
	want = "commit refs/heads/main\nauthor \"Old \\\"Name\\\"\" <new@example.com> 1 +0000\ncommitter C <c@e> 1 +0000\ndata 2\nhi\n"
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestParseIdent(t *testing.T) {
	cases := []struct {
		line    string
		name    string
		decoded string
		when    string
	}{
		{"Plain Name <e@x> 1700000000 +0800", "Plain Name", "", "1700000000 +0800"},
		{"Name <e@x> -100 -0530", "Name", "", "-100 -0530"},
		{`"Quoted \"x\"" <e@x> 1 +0000`, `"Quoted \"x\""`, `Quoted "x"`, "1 +0000"},
		{`"N\303\241me" <e@x> 1 +0000`, `"N\303\241me"`, "Náme", "1 +0000"},
		// Not a well-formed C string: no decoded form.
		{`"Lead <e@x> 1 +0000`, `"Lead`, "", "1 +0000"},
		{`back\slash <e@x> 1 +0000`, `back\slash`, "", "1 +0000"},
	}
	for _, tt := range cases {
		got, err := parseIdent(tt.line)
		if err != nil {
			t.Errorf("parseIdent(%q): %v", tt.line, err)
			continue
		}
		if got.Name != tt.name || got.Decoded != tt.decoded || got.When != tt.when {
			t.Errorf("parseIdent(%q) = %q / %q / %q, want %q / %q / %q",
				tt.line, got.Name, got.Decoded, got.When, tt.name, tt.decoded, tt.when)
		}
	}
}

// A file named "data" or "data.txt" must not be parsed as a data command.
func TestRewriteFilePathNotData(t *testing.T) {
	in := `commit refs/heads/main
author Old Name <old@example.com> 1 +0000
committer Old Name <old@example.com> 1 +0000
data 4
body
M 100644 :1 data.txt
M 100644 :2 data
`
	got, _ := rewrite(t, in)
	if !strings.Contains(got, "M 100644 :1 data.txt\nM 100644 :2 data\n") {
		t.Errorf("file paths mangled:\n%s", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
