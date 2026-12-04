package cli

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mattn/go-isatty"
	"github.com/rsdoiel/cmarkfind/corpus"
)

const (
	lineWidth   = 79                     // the terminal line, one under the usual width
	barWidth    = 20                     // the cells of the bar
	redrawEvery = 100 * time.Millisecond // the line is drawn no more often
	plainEvery  = 30 * time.Second       // off a terminal, a line no more often
	leftAfter   = 5                      // page requests before the time left is said
	leastPath   = 8                      // a path with less room than this is left out
)

// isTerminal reports whether w is a terminal; the tests replace it.
var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

// buildView draws the progress of a web build on standard error (cmarkfind
// DR-0032): on a terminal one line redrawn in place, elsewhere a plain line
// when the number of pages is known and then at most one every 30s.
type buildView struct {
	w        io.Writer
	terminal bool
	now      func() time.Time

	last    corpus.BuildProgress
	walked  time.Time // when Total was first known
	wrote   time.Time // the last line drawn or written
	drawn   int       // the length of the line on the terminal
	pending bool      // last has not been drawn
}

func (o *out) newBuildView() *buildView {
	return &buildView{w: o.stderr, terminal: isTerminal(o.stderr), now: time.Now}
}

// show takes one report of the build.
func (v *buildView) show(p corpus.BuildProgress) {
	now := v.now()
	changed := p.Phase != v.last.Phase
	v.last = p
	first := v.walked.IsZero() && p.Total > 0
	if first {
		v.walked = now
	}
	if !v.terminal {
		if p.Phase == corpus.PhasePages && p.Total > 0 && (first || now.Sub(v.wrote) >= plainEvery) {
			fmt.Fprintln(v.w, appName+": "+plainLine(p))
			v.wrote = now
		}
		return
	}
	if v.pending = !changed && now.Sub(v.wrote) < redrawEvery; !v.pending {
		v.draw(now)
	}
}

// end leaves the terminal's line as the build last reported and ends it, so
// that what is written next starts a line of its own.
func (v *buildView) end() {
	if !v.terminal {
		return
	}
	if v.pending {
		v.draw(v.now())
		v.pending = false
	}
	if v.drawn > 0 {
		fmt.Fprintln(v.w)
		v.drawn = 0
	}
}

// draw writes the line over the one there, blanking what a longer one left.
func (v *buildView) draw(now time.Time) {
	line := v.line(now)
	n := utf8.RuneCountInString(line)
	fmt.Fprint(v.w, "\r"+line+strings.Repeat(" ", max(0, v.drawn-n)))
	v.drawn, v.wrote = n, now
}

// line is the terminal's line for the last report.
func (v *buildView) line(now time.Time) string {
	p := v.last
	var head string
	switch {
	case p.Total == 0:
		head = "reading the table of contents"
	default:
		full := barWidth * p.Done / p.Total
		head = fmt.Sprintf("[%s%s]  %d/%d  %s", strings.Repeat("#", full), strings.Repeat(".", barWidth-full), p.Done, p.Total, strings.Join(outcomes(p), ", "))
		if p.Phase == corpus.PhaseIndexing {
			return cutLine(head + "  writing the index")
		}
		// a page robots.txt keeps out is dealt with in no time
		if asked := p.Done - p.Forbidden; asked >= leftAfter && p.Done < p.Total {
			head += "  about " + timeLeft(now.Sub(v.walked)/time.Duration(asked)*time.Duration(p.Total-p.Done)) + " left"
		}
	}
	if p.Address == "" {
		return cutLine(head)
	}
	head += "  " + answerOf(p) + " "
	room := lineWidth - utf8.RuneCountInString(head)
	if room < leastPath {
		return cutLine(strings.TrimRight(head, " "))
	}
	return head + shortenMiddle(pathOnly(p.Address), room)
}

// plainLine is the line written off a terminal.
func plainLine(p corpus.BuildProgress) string {
	line := fmt.Sprintf("%d of %d pages, %s, %d left", p.Done, p.Total, strings.Join(outcomes(p), ", "), p.Total-p.Done)
	if p.Address == "" { // nothing has been asked yet
		return line
	}
	return line + fmt.Sprintf(", last %s %s", answerOf(p), clean(p.Address))
}

// outcomes counts the pages dealt with; read is always said, the others when
// there are any.
func outcomes(p corpus.BuildProgress) []string {
	out := []string{fmt.Sprintf("%d read", p.Read)}
	for _, c := range []struct {
		n    int
		word string
	}{{p.Missing, "missing"}, {p.Failed, "failed"}, {p.Forbidden, "forbidden"}, {p.Skipped, "skipped"}} {
		if c.n > 0 {
			out = append(out, fmt.Sprintf("%d %s", c.n, c.word))
		}
	}
	return out
}

func answerOf(p corpus.BuildProgress) string {
	if p.Status == 0 {
		return "no answer"
	}
	return fmt.Sprint(p.Status)
}

// timeLeft is a rough time, rounded up: seconds, minutes, or hours and minutes.
func timeLeft(d time.Duration) string {
	if d < time.Minute {
		return wholeSeconds(d)
	}
	m := int(roundUp(d, time.Minute) / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh%dm", m/60, m%60)
}

// pathOnly is the path of an address, escaped to ASCII, so that a character is
// a column; the outline's addresses are the site's to choose.
func pathOnly(addr string) string {
	addr = clean(addr)
	if u, err := url.Parse(addr); err == nil && u.Path != "" {
		return u.EscapedPath()
	}
	return addr
}

// shortenMiddle cuts s to at most n characters, keeping its start and its end.
func shortenMiddle(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	head := (n - 1) / 2
	return string(r[:head]) + "…" + string(r[len(r)-(n-1-head):])
}

func cutLine(s string) string {
	if r := []rune(s); len(r) > lineWidth {
		return string(r[:lineWidth])
	}
	return s
}
