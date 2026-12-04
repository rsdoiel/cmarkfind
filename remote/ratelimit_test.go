package remote_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind/remote"
	"github.com/rsdoiel/markdownweb/fetch"
)

// PL-0006 slice 9 (#10): discover reports the rate limit headers of the answers
// it was sent, as they were sent.

// withHeaders makes a fake send headers with the answer for a path.
func withHeaders(f *fake, headers map[string]http.Header) {
	next := f.Config.Handler
	f.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name, values := range headers[r.URL.Path] {
			for _, v := range values {
				w.Header().Add(name, v)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func limits(s *remote.Survey) (out []string) {
	for _, l := range s.RateLimits {
		out = append(out, fmt.Sprintf("%s: %s (%d)", l.Name, l.Value, l.Status))
	}
	return out
}

func TestSurveyReportsTheRateLimitHeadersAsSent(t *testing.T) {
	f := newFake(t, map[string]string{"/.well-known/toc.opml": opml3})
	withHeaders(f, map[string]http.Header{
		"/.well-known/toc.opml": {
			"Ratelimit":             {`"default";r=50;t=30`},
			"Ratelimit-Policy":      {`"default";q=100;w=60`, `"day";q=1000;w=86400`},
			"X-Ratelimit-Remaining": {"41"},
			"X-Powered-By":          {"nothing to report"},
		},
		"/opensearch.xml": {"Ratelimit-Reset": {"12"}}, // with a 404
	})
	s := survey(t, f)
	want := []string{
		`RateLimit: "default";r=50;t=30 (200)`,
		`RateLimit-Policy: "default";q=100;w=60, "day";q=1000;w=86400 (200)`,
		`RateLimit-Reset: 12 (404)`,
		`X-RateLimit-Remaining: 41 (200)`,
	}
	if got := limits(s); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s.RateLimits[0].Address != f.URL+"/.well-known/toc.opml" || s.Answers == 0 {
		t.Errorf("%+v, %d answers", s.RateLimits[0], s.Answers)
	}
}

func TestSurveyKeepsTheLastValueOfARateLimitHeader(t *testing.T) {
	f := newFake(t, map[string]string{})
	withHeaders(f, map[string]http.Header{
		"/.well-known/toc.opml":    {"X-Ratelimit-Remaining": {"9"}},
		"/.well-known/bonbon.json": {"X-Ratelimit-Remaining": {"8"}},
	})
	s := survey(t, f)
	if got := limits(s); !slices.Equal(got, []string{"X-RateLimit-Remaining: 8 (404)"}) {
		t.Errorf("%q", got)
	}
}

// A published index's pointer file and manifest are not read by the path the
// other addresses are.
func TestSurveyReadsTheHeadersOfAPublishedIndex(t *testing.T) {
	srv := serve(t, buildIndex(t, 3))
	files := srv.Config.Handler
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/cmarkfind.json":
			w.Header().Set("X-Ratelimit-Limit", "100")
		case "/cmarkfind/manifest.json":
			w.Header().Set("Ratelimit-Limit", "200")
		}
		files.ServeHTTP(w, r)
	})
	s := surveyAt(t, srv.URL+"/")
	want := []string{"RateLimit-Limit: 200 (200)", "X-RateLimit-Limit: 100 (404)"}
	if got := limits(s); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestAStoppingAnswerIsReportedWithItsHeaders(t *testing.T) {
	for _, path := range []string{"/.well-known/toc.opml", "/.well-known/cmarkfind.json"} {
		f := newFake(t, map[string]string{})
		f.status = map[string]int{path: 429}
		withHeaders(f, map[string]http.Header{path: {"Ratelimit-Remaining": {"0"}}})
		opts, _ := polite(true)
		opts.StrictRobots = true
		s, err := remote.Inspect(context.Background(), opts, f.URL+"/")
		if !errors.Is(err, fetch.ErrStopped) || s == nil {
			t.Fatalf("%s: %v %+v", path, err, s)
		}
		if got := limits(s); !slices.Equal(got, []string{"RateLimit-Remaining: 0 (429)"}) {
			t.Errorf("%s: %q", path, got)
		}
		if r := f.requests(); r[len(r)-1] != path {
			t.Errorf("%s: asked after the stop: %q", path, r)
		}
	}
}

// The names and sizes of headers are the site's to choose.
func TestRateLimitHeadersAreBounded(t *testing.T) {
	h := http.Header{}
	for i := 0; i < 100; i++ {
		h.Set(fmt.Sprintf("X-Ratelimit-N%03d", i), strings.Repeat("é", 1000))
	}
	f := newFake(t, map[string]string{})
	withHeaders(f, map[string]http.Header{"/": h})
	s := survey(t, f)
	if len(s.RateLimits) != 20 {
		t.Fatalf("%d headers kept", len(s.RateLimits))
	}
	if v := s.RateLimits[0].Value; len(v) > 210 || !strings.HasSuffix(v, "…") || strings.ContainsRune(v, '�') {
		t.Errorf("%d bytes: %q", len(v), v)
	}
}
