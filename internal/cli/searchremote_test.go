package cli

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// search of a referenced index set through the verbs: paced, kept, refused.

func TestSearchOfAReferenceIsPacedAndTheSecondAsksNothing(t *testing.T) {
	s, db := downloaded(t, "reference")
	before := len(s.asked())
	resetWaits()
	if r := do(t, onFile, db, "search", "tomatoes"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	got := s.asked()[before:]
	if len(got) < 3 || got[0] != "/robots.txt" {
		t.Fatalf("asked %q", got)
	}
	if w := waited(); len(w) != len(got)-1 || slices.Min(w).Round(100*time.Millisecond) != time.Second {
		t.Errorf("%d requests, waits %v", len(got), w)
	}
	before = len(s.asked())
	if r := do(t, onFile, db, "search", "tomatoes"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := s.asked()[before:]; len(got) != 0 {
		t.Errorf("the second search asked %q", got)
	}
}

func TestSearchOfAReferenceUnderALongCrawlDelayIsRefused(t *testing.T) {
	s, db := downloaded(t, "reference")
	s.put("/robots.txt", "User-agent: *\nCrawl-delay: 3600\n")
	before := len(s.asked())
	r := do(t, onFile, db, "search", "tomatoes")
	if r.code != 1 || !strings.Contains(r.errOut, "Crawl-delay") {
		t.Errorf("%+v", r)
	}
	if got := s.asked()[before:]; !slices.Equal(got, []string{"/robots.txt"}) {
		t.Errorf("asked %q", got)
	}
}

func TestSearchOfAReferenceStoppedExits69(t *testing.T) {
	s, db := downloaded(t, "reference")
	next := s.Config.Handler
	s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.WriteHeader(500)
			return
		}
		next.ServeHTTP(w, r)
	})
	r := do(t, onFile, db, "search", "tomatoes")
	if r.code != 69 || !strings.Contains(r.errOut, "robots.txt answered HTTP 500") {
		t.Errorf("%+v", r)
	}
}
