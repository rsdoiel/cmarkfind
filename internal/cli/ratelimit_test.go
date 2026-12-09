package cli

import (
	"net/http"
	"strings"
	"testing"
)

// PL-0006 slice 9 (#10): discover reports the rate limit headers of a site.

const notStated = "rate limits not stated in the response headers"

// limited publishes a site whose answer for path carries headers and, when
// status is not 0, that status.
func limited(t *testing.T, path string, status int, headers map[string]string) *site {
	s := publish(t, "")
	s.put("/.well-known/toc.opml", oneOutline)
	next := s.Config.Handler
	s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			next.ServeHTTP(w, r)
			return
		}
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		if status != 0 {
			w.WriteHeader(status)
			return
		}
		next.ServeHTTP(w, r)
	})
	return s
}

func TestDiscoverReportsRateLimitHeaders(t *testing.T) {
	s := limited(t, "/.well-known/toc.opml", 0, map[string]string{"X-RateLimit-Limit": "60", "RateLimit-Policy": "100;w=60\u0085"})
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	from := " (HTTP 200 from " + s.URL + "/.well-known/toc.opml)"
	lines(t, r.out,
		"rate limit RateLimit-Policy: 100;w=60"+from, // a control character is not printed
		"rate limit X-RateLimit-Limit: 60"+from,
	)
	absentLines(t, r.out, notStated)
	j := parseJSON(t, do(t, onFile, newDB(t), "discover", "-json", s.root()).out)
	l, _ := j["rate_limits"].([]any)
	if len(l) != 2 {
		t.Fatalf("%v", j["rate_limits"])
	}
	m := l[1].(map[string]any)
	if m["name"] != "X-RateLimit-Limit" || m["value"] != "60" || m["status"] != 200.0 || m["address"] != s.URL+"/.well-known/toc.opml" {
		t.Errorf("%v", m)
	}
}

func TestDiscoverSaysRateLimitsAreNotStated(t *testing.T) {
	s := limited(t, "/none", 0, nil)
	r := do(t, onFile, newDB(t), "discover", s.root())
	lines(t, r.out, notStated)
	j := parseJSON(t, do(t, onFile, newDB(t), "discover", "-json", s.root()).out)
	if l, ok := j["rate_limits"].([]any); !ok || len(l) != 0 {
		t.Errorf("%v", j["rate_limits"])
	}
}

func TestDiscoverReportsTheAnswerThatStopsIt(t *testing.T) {
	for _, status := range []int{429, 503} {
		s := limited(t, "/.well-known/toc.opml", status, map[string]string{"X-RateLimit-Remaining": "0"})
		r := do(t, onFile, newDB(t), "discover", s.root())
		if r.code != 69 || !strings.Contains(r.out, "rate limit X-RateLimit-Remaining: 0 (HTTP ") || !strings.Contains(r.out, "stopped; nothing more was asked") {
			t.Errorf("%d: %+v", status, r)
		}
		absentLines(t, r.out, "well-known toc.opml not found", notStated)
	}
}

// A wait too long to sit out ends the run without the answer's headers; the
// message gives the wait, so the report does not say no limit was stated.
func TestDiscoverDoesNotSayNothingIsStatedAfterALongRetryAfter(t *testing.T) {
	s := limited(t, "/.well-known/toc.opml", 429, map[string]string{"Retry-After": "3600"})
	r := do(t, onFile, newDB(t), "discover", s.root())
	if r.code != 69 || !strings.Contains(r.errOut, "asks to wait 1h0m0s") {
		t.Fatalf("%+v", r)
	}
	absentLines(t, r.out, notStated)
}

// Nothing but robots.txt was asked, and its headers are not seen.
func TestDiscoverSaysNothingOfRateLimitsWhenItReadNoHeaders(t *testing.T) {
	s := publish(t, "")
	s.put("/robots.txt", "User-agent: *\nCrawl-delay: 60\n")
	r := do(t, onFile, newDB(t), "discover", s.root())
	absentLines(t, r.out, "rate limit")
	if j := parseJSON(t, do(t, onFile, newDB(t), "discover", "-json", s.root()).out); j["rate_limits"] != nil {
		t.Errorf("%v", j["rate_limits"])
	}
}
