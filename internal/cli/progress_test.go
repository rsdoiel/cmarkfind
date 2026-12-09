package cli

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// cmarkfind DR-0032 (#12): indexer build draws its progress on standard error.

type view struct {
	b   bytes.Buffer
	now time.Time
	*buildView
}

func newView(terminal bool) *view {
	v := &view{now: time.Unix(1000, 0)}
	v.buildView = &buildView{w: &v.b, terminal: terminal, now: func() time.Time { return v.now }}
	return v
}

// after shows p once d has passed and returns what that wrote.
func (v *view) after(d time.Duration, p corpus.BuildProgress) string {
	v.now = v.now.Add(d)
	at := v.b.Len()
	v.show(p)
	return v.b.String()[at:]
}

const tocAddr = "https://example.org/.well-known/toc.opml"

func pages(done, total, read int, addr string) corpus.BuildProgress {
	return corpus.BuildProgress{Phase: corpus.PhasePages, Address: addr, Status: 200, Done: done, Total: total, Read: read}
}

func TestOffATerminalALineComesWithTheTotalAndThenEveryThirtySeconds(t *testing.T) {
	v := newView(false)
	if got := v.after(0, corpus.BuildProgress{Phase: corpus.PhaseOutline, Address: tocAddr, Status: 200}); got != "" {
		t.Errorf("before the total: %q", got)
	}
	if got, want := v.after(time.Second, pages(0, 212, 0, tocAddr)), "cmarkfind: 0 of 212 pages, 0 read, 212 left, last 200 "+tocAddr+"\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := v.after(29*time.Second, pages(20, 212, 20, "https://example.org/t.md")); got != "" {
		t.Errorf("after 29s: %q", got)
	}
	p := pages(40, 212, 38, "https://example.org/blog/p.md")
	p.Failed = 2
	if got, want := v.after(time.Second, p), "cmarkfind: 40 of 212 pages, 38 read, 2 failed, 172 left, last 200 https://example.org/blog/p.md\n"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := v.after(time.Second, pages(41, 212, 39, "https://example.org/q.md")); got != "" {
		t.Errorf("the 30s start again: %q", got)
	}
	p = pages(42, 212, 40, "https://example.org/\x1b[2J.md")
	p.Status = 0
	if got := v.after(time.Minute, p); !strings.HasSuffix(got, "last no answer https://example.org/[2J.md\n") {
		t.Errorf("%q", got)
	}
	at := v.b.Len()
	v.end()
	if v.b.Len() != at {
		t.Errorf("the end wrote %q", v.b.String()[at:])
	}
}

// screen is the line a terminal shows after the bytes written to it.
func screen(s string) string {
	s = strings.TrimSuffix(s, "\n")
	s = s[strings.LastIndex(s, "\n")+1:]
	line := ""
	for _, part := range strings.Split(s, "\r") {
		if n := utf8.RuneCountInString(part); n < utf8.RuneCountInString(line) {
			part += string([]rune(line)[n:])
		}
		line = part
	}
	return strings.TrimRight(line, " ")
}

func TestOnATerminalOneLineIsRedrawn(t *testing.T) {
	v := newView(true)
	v.after(0, corpus.BuildProgress{Phase: corpus.PhaseOutline, Address: tocAddr, Status: 200})
	if got, want := screen(v.b.String()), "reading the table of contents  200 /.well-known/toc.opml"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	v.after(time.Second, pages(0, 212, 0, tocAddr))
	// 4 pages in 8s: too few to say what is left
	v.after(8*time.Second, pages(4, 212, 4, "https://example.org/d.md"))
	if got, want := screen(v.b.String()), "[....................]  4/212  4 read  200 /d.md"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	// 40 pages in 80s: 172 left at 2s are 344s; 70 columns leave the path 9
	p := pages(40, 212, 38, "https://example.org/blog/p.md?x=1")
	p.Failed = 2
	v.after(72*time.Second, p)
	if got, want := screen(v.b.String()), "[###.................]  40/212  38 read, 2 failed  about 6m left  200 /blo…p.md"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if strings.Contains(v.b.String(), "\n") {
		t.Errorf("a new line: %q", v.b.String())
	}
	v.end()
	if !strings.HasSuffix(v.b.String(), "\n") {
		t.Errorf("not ended: %q", v.b.String())
	}
}

func TestTheTerminalLineIsAtMostSeventyNineAndShortensThePathInTheMiddle(t *testing.T) {
	v := newView(true)
	v.after(0, pages(0, 3, 0, tocAddr))
	v.after(time.Second, pages(1, 3, 1, "https://example.org/start/"+strings.Repeat("x", 200)+"/\x1b\u009bend.md"))
	got := screen(v.b.String())
	if utf8.RuneCountInString(got) != 79 || !strings.Contains(got, "200 /start/x") || !strings.Contains(got, "…") || !strings.HasSuffix(got, "end.md") {
		t.Errorf("%d: %q", utf8.RuneCountInString(got), got)
	}
	if strings.ContainsAny(v.b.String(), "\x1b\u009b") {
		t.Errorf("a control character: %q", v.b.String())
	}
	p := pages(50000, 100000, 20000, "https://example.org/a.md")
	p.Missing, p.Failed, p.Forbidden, p.Skipped = 10000, 10000, 5000, 5000
	v.after(time.Hour, p)
	if got := screen(v.b.String()); utf8.RuneCountInString(got) > 79 {
		t.Errorf("%d: %q", utf8.RuneCountInString(got), got)
	}
}

func TestTheTerminalLineIsDrawnAtMostTenTimesASecondAndEndsAsItLastWas(t *testing.T) {
	v := newView(true)
	v.after(0, pages(0, 100, 0, tocAddr))
	drawn := 0
	for i := 1; i <= 50; i++ { // 50 pages in half a second
		if v.after(10*time.Millisecond, pages(i, 100, i, fmt.Sprintf("https://example.org/%d.md", i))) != "" {
			drawn++
		}
	}
	if drawn != 5 {
		t.Errorf("drawn %d times", drawn)
	}
	v.after(time.Millisecond, pages(51, 100, 51, "https://example.org/last.md"))
	v.end()
	if got := screen(v.b.String()); !strings.Contains(got, "51/100") || !strings.Contains(got, "/last.md") {
		t.Errorf("%q", got)
	}
	w := newView(true)
	w.after(0, pages(0, 2, 0, tocAddr))
	p := pages(2, 2, 2, "https://example.org/b.md")
	p.Phase = corpus.PhaseIndexing
	w.after(time.Millisecond, p)
	if got, want := screen(w.b.String()), "[####################]  2/2  2 read  writing the index"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestABuildWritesProgressOnStandardErrorOnly(t *testing.T) {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", `<opml version="2.0"><head/><body><outline text="a" url="`+s.URL+`/a.md"/></body></opml>`)
	s.put("/a.md", "# A\n\notter\n")
	line := "cmarkfind: 0 of 1 pages, 0 read, 1 left, last 200 " + s.setName() + "\n"
	for _, args := range [][]string{{"indexer", "build", s.root()}, {"indexer", "build", "-json", s.root()}} {
		r := do(t, append([]string{onFile, newDB(t)}, args...)...)
		if r.code != 0 || r.errOut != line || strings.Contains(r.out, "pages,") {
			t.Errorf("%+v, want %q on standard error", r, line)
		}
	}
	// a terminal gets the line, ended before the report; the report is the same
	db := newDB(t)
	do(t, onFile, db, "indexer", "build", s.root())
	plain := do(t, onFile, db, "indexer", "build", s.root())
	was := isTerminal
	isTerminal = func(io.Writer) bool { return true }
	defer func() { isTerminal = was }()
	for _, args := range [][]string{{"indexer", "build", s.root()}, {"indexer", "replace", s.setName()}} {
		r := do(t, append([]string{onFile, db}, args...)...)
		if r.code != plain.code || r.out != plain.out || !strings.HasPrefix(r.errOut, "\r") || !strings.HasSuffix(r.errOut, "\n") || !strings.Contains(screen(r.errOut), "1/1") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	// a folder reports nothing
	if r := do(t, onFile, newDB(t), "indexer", "build", localSite(t)); r.errOut != "" && strings.Contains(r.errOut, "\r") {
		t.Errorf("%+v", r)
	}
}
