package corpus

import (
	"slices"
	"testing"
)

func TestDocumentLinksAreWebAddressesEachOnceAsWritten(t *testing.T) {
	doc := `Bare https://example.org/bare.md and www.example.net/page here.

| a table |
|---|
| [cell](http://example.org/cell.md) |

[parens](<https://example.org/a_(b).md>) [amp](https://example.org/s?a=1&amp;b=2)
[again](https://example.org/bare.md#there) ![image](https://example.org/i.png)
[![badge](https://example.org/badge.png)](https://example.org/linked.md)
[ftp](ftp://example.org/x) [script](javascript:alert(1)) <someone@example.org>
`
	want := []string{
		"https://example.org/bare.md", "http://www.example.net/page", "http://example.org/cell.md",
		"https://example.org/a_(b).md", "https://example.org/s?a=1&b=2", "https://example.org/linked.md",
	}
	if got := documentLinks([]byte(doc)); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// goldmark's task list takes "[x](" for a checkbox, which GitHub does not,
// since a checkbox is followed by a space. The address was then found only when
// it looked like a bare one, and as far as a bare one goes.
func TestALinkTitledLikeACheckboxIsALink(t *testing.T) {
	doc := `- [x](https://example.org/x.md) (2026-12-04)
- [X](http://localhost:8080/upper.md)
- [ ](http://192.168.1.2/blank.md)
- [x](https://example.org/ends-in-a-dot.)
- [x](<https://example.org/a b.md>)
- [x] done, see [there](https://example.org/there.md)
- [ ] to do: https://example.org/todo.md
`
	want := []string{
		"https://example.org/x.md", "http://localhost:8080/upper.md", "http://192.168.1.2/blank.md",
		"https://example.org/ends-in-a-dot.", "https://example.org/a%20b.md",
		"https://example.org/there.md", "https://example.org/todo.md",
	}
	if got := documentLinks([]byte(doc)); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestHostOfIgnoresCaseAndADefaultPort(t *testing.T) {
	for in, want := range map[string]string{
		"https://Example.org:443/a": "example.org", "http://example.org:80/": "example.org",
		"http://example.org:8080/": "example.org:8080", "https://example.org:80/": "example.org:80",
	} {
		if got := hostOf(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}
