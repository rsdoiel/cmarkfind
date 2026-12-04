package remote

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rsdoiel/markdownweb/fetch"
)

// A site chooses the names and sizes of its headers.
const (
	maxRateLimits     = 20
	maxRateLimitValue = 200
)

/** RateLimit is a response header that speaks of a rate limit, as a site sent
 * it. The value is not interpreted: there is no one form for these headers.
 *
 * Fields:
 *   Name (string)    — Retry-After, RateLimit, RateLimit-… or X-RateLimit-…
 *   Value (string)   — the value as sent; several of one answer are joined by ", ", and a long one is cut off with "…"
 *   Status (int)     — the status of the answer that carried it
 *   Address (string) — the address that answered
 */
type RateLimit struct {
	Name    string
	Value   string
	Status  int
	Address string
}

// rateLimitName gives a header's name in its usual spelling (net/http keeps no
// other than its own), "" when the header is not about a rate limit.
func rateLimitName(key string) string {
	k := http.CanonicalHeaderKey(key)
	if k == "Retry-After" {
		return k
	}
	if k == "Ratelimit" {
		return "RateLimit"
	}
	for from, to := range map[string]string{"Ratelimit-": "RateLimit-", "X-Ratelimit-": "X-RateLimit-"} {
		if rest, ok := strings.CutPrefix(k, from); ok {
			return to + rest
		}
	}
	return ""
}

// note reads the rate limit headers of one answer. The last value a name was
// sent with is the one kept, and the list is in the order of the names.
func (s *Survey) note(res *fetch.Result) {
	if res == nil {
		return
	}
	s.Answers++
	for _, key := range slices.Sorted(maps.Keys(res.Header)) {
		name := rateLimitName(key)
		if name == "" {
			continue
		}
		l := RateLimit{Name: name, Value: cut(strings.Join(res.Header[key], ", ")), Status: res.Status, Address: res.FinalURL}
		at, there := slices.BinarySearchFunc(s.RateLimits, name, func(l RateLimit, n string) int { return strings.Compare(l.Name, n) })
		switch {
		case there:
			s.RateLimits[at] = l
		case len(s.RateLimits) < maxRateLimits:
			s.RateLimits = slices.Insert(s.RateLimits, at, l)
		}
	}
}

// cut shortens a long value at a whole character.
func cut(v string) string {
	if len(v) <= maxRateLimitValue {
		return v
	}
	n := maxRateLimitValue
	for n > 0 && !utf8.RuneStart(v[n]) {
		n--
	}
	return v[:n] + "…"
}
