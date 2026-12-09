package server_test

import (
	"encoding/xml"
	"strings"
	"testing"
)

// A proxy on the same machine sends the service's own Host, so the addresses
// in /opensearch.xml must come from X-Forwarded-Host and X-Forwarded-Proto
// when the proxy set them (wsfn host = "backend", nginx).

func searchTemplates(t *testing.T, body string) []string {
	t.Helper()
	var d struct {
		Urls []struct {
			Template string `xml:"template,attr"`
		} `xml:"Url"`
	}
	if err := xml.Unmarshal([]byte(body), &d); err != nil {
		t.Fatalf("not an OpenSearch description: %v\n%s", err, body)
	}
	var out []string
	for _, u := range d.Urls {
		out = append(out, u.Template)
	}
	return out
}

func TestTheDescriptionNamesTheHostAndSchemeAProxyForwarded(t *testing.T) {
	e := started(t)
	r := must(t, e.get("/opensearch.xml", "X-Forwarded-Host", "harvey.local:8080", "X-Forwarded-Proto", "https"), 200)
	got := searchTemplates(t, r.body)
	if len(got) != 4 {
		t.Fatalf("%d Url elements, want 4", len(got))
	}
	for _, u := range got {
		if !strings.HasPrefix(u, "https://harvey.local:8080/") {
			t.Errorf("template %q does not start with the forwarded address", u)
		}
	}
	if strings.Contains(r.body, "127.0.0.1") {
		t.Errorf("the description still names the service's own address:\n%s", r.body)
	}
}

func TestForwardedHostAloneKeepsHTTPAndNoHeadersKeepsTheHostAsked(t *testing.T) {
	e := started(t)
	for _, u := range searchTemplates(t, must(t, e.get("/opensearch.xml", "X-Forwarded-Host", "harvey.local"), 200).body) {
		if !strings.HasPrefix(u, "http://harvey.local/") {
			t.Errorf("template %q, want http://harvey.local/...", u)
		}
	}
	for _, u := range searchTemplates(t, must(t, e.get("/opensearch.xml"), 200).body) {
		if !strings.HasPrefix(u, e.base()+"/") {
			t.Errorf("template %q, want it to start with %s/", u, e.base())
		}
	}
}

func TestABadForwardedValueIsIgnoredNotTrusted(t *testing.T) {
	e := started(t)
	for _, c := range [][2]string{
		{"X-Forwarded-Host", `evil.example"><x`},
		{"X-Forwarded-Host", "a.example/path"},
		{"X-Forwarded-Host", "user@a.example"},
		{"X-Forwarded-Host", "a b"},
		{"X-Forwarded-Host", ""},
		{"X-Forwarded-Proto", "javascript"},
		{"X-Forwarded-Proto", "ftp"},
	} {
		r := must(t, e.get("/opensearch.xml", c[0], c[1]), 200)
		for _, u := range searchTemplates(t, r.body) {
			if !strings.HasPrefix(u, e.base()+"/") {
				t.Errorf("%s %q: template %q, want the address asked for (%s)", c[0], c[1], u, e.base())
			}
		}
	}
}

func TestAProxyChainsForwardedValueIsTheFirstOne(t *testing.T) {
	e := started(t)
	r := must(t, e.get("/opensearch.xml", "X-Forwarded-Host", "harvey.local:8080, inner.example", "X-Forwarded-Proto", "https, http"), 200)
	for _, u := range searchTemplates(t, r.body) {
		if !strings.HasPrefix(u, "https://harvey.local:8080/") {
			t.Errorf("template %q, want the first forwarded host and scheme", u)
		}
	}
}
