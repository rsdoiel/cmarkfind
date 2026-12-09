package server_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rsdoiel/cmarkfind/server"
)

// Issue 5: a listen address and the Host names answered, for a service on a
// local network. The default stays this machine and no other.

// lanIP is a non-loopback IPv4 address of this machine, or "" when there is none.
func lanIP() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
			return ipn.IP.String()
		}
	}
	return ""
}

// startOn is start with a listener on addr.
func startOn(t *testing.T, addr string, s server.Settings) *env {
	t.Helper()
	db, _ := mainCorpus(t)
	srv := server.New(db, s, testVersion)
	ln, err := server.ListenAddr(addr, 0)
	if err != nil {
		t.Fatalf("ListenAddr(%q): %v", addr, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("the server did not stop")
		}
	})
	return &env{t: t, db: db, srv: srv, ln: ln, port: ln.Addr().(*net.TCPAddr).Port}
}

// getAt asks the server at host:port of the listener (not the env's loopback address).
func (e *env) getAt(host, path string, hdr ...string) resp {
	e.t.Helper()
	req, _ := http.NewRequest("GET", fmt.Sprintf("http://%s:%d%s", host, e.port, path), nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		if strings.EqualFold(hdr[i], "Host") {
			req.Host = hdr[i+1]
		} else {
			req.Header.Set(hdr[i], hdr[i+1])
		}
	}
	r, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		e.t.Fatalf("GET %s: %v", host, err)
	}
	defer r.Body.Close()
	b := new(strings.Builder)
	buf := make([]byte, 4096)
	for {
		n, err := r.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp{r.StatusCode, r.Header, b.String()}
}

func TestAddressAndHostsAreSettingsWithLoopbackAndNoExtraHostsAsDefault(t *testing.T) {
	db := openCorpus(t)
	s, stored, err := server.ReadSettings(context.Background(), db)
	if err != nil || s.Address != "127.0.0.1" || len(s.Hosts) != 0 || stored["address"] || stored["hosts"] {
		t.Fatalf("defaults: %+v %v %v", s, stored, err)
	}
	if d := server.Defaults(); d.Address != "127.0.0.1" || !d.Info {
		t.Errorf("Defaults: %+v", d)
	}
	has := map[string]bool{}
	for _, n := range server.SettingNames {
		has[n] = true
	}
	if !has["address"] || !has["hosts"] {
		t.Errorf("SettingNames lacks address or hosts: %v", server.SettingNames)
	}
}

func TestAGoodAddressAndHostsAreStoredNormalizedAndABadOneIsRefused(t *testing.T) {
	db := openCorpus(t)
	ctx := context.Background()
	for _, v := range []string{"0.0.0.0", "192.168.86.24", "127.0.0.1", "::1", "::"} {
		if err := server.WriteSetting(ctx, db, "address", v); err != nil {
			t.Errorf("address %q refused: %v", v, err)
		}
	}
	for _, v := range []string{"harvey.local", "", "256.1.1.1", "1.2.3.4:80", "fe80::1%eth0", " 1.2.3.4", "localhost", "1.2.3"} {
		if err := server.WriteSetting(ctx, db, "address", v); err == nil {
			t.Errorf("address %q was accepted", v)
		}
	}
	if err := server.WriteSetting(ctx, db, "hosts", "Harvey.Local, harvey.lan,192.168.86.24,harvey.local:8080"); err != nil {
		t.Fatalf("hosts: %v", err)
	}
	s, stored, _ := server.ReadSettings(ctx, db)
	if got := strings.Join(s.Hosts, "|"); got != "harvey.local|harvey.lan|192.168.86.24|harvey.local:8080" || !stored["hosts"] {
		t.Errorf("hosts read back as %q (stored %v)", got, stored["hosts"])
	}
	if err := server.WriteSetting(ctx, db, "hosts", ""); err != nil {
		t.Errorf("an empty hosts list was refused: %v", err)
	}
	for _, v := range []string{"a b", "a/b", "a,,b", `evil"`, "user@x", ".", "-a", "a.example:0x1", "a:99999", strings.Repeat("h,", 16) + "h", "名前"} {
		if err := server.WriteSetting(ctx, db, "hosts", v); err == nil {
			t.Errorf("hosts %q was accepted", v)
		}
	}
}

func TestInfoDefaultsOffForAnAddressBeyondThisMachineUnlessStoredOn(t *testing.T) {
	db := openCorpus(t)
	ctx := context.Background()
	server.WriteSetting(ctx, db, "address", "0.0.0.0")
	if s, stored, _ := server.ReadSettings(ctx, db); s.Info || stored["info"] {
		t.Errorf("0.0.0.0, info never stored: Info=%v stored=%v, want off and not stored", s.Info, stored["info"])
	}
	server.WriteSetting(ctx, db, "info", "on")
	if s, stored, _ := server.ReadSettings(ctx, db); !s.Info || !stored["info"] {
		t.Errorf("an explicit info on must win: %v %v", s.Info, stored["info"])
	}
	server.WriteSetting(ctx, db, "info", "default")
	server.WriteSetting(ctx, db, "address", "::1")
	if s, _, _ := server.ReadSettings(ctx, db); !s.Info {
		t.Errorf("a loopback address keeps info on by default")
	}
	server.WriteSetting(ctx, db, "address", "default")
	if s, _, _ := server.ReadSettings(ctx, db); !s.Info {
		t.Errorf("the default address keeps info on")
	}
}

func TestHostsAddNamesAnsweredWithThePortOrExactlyAsListed(t *testing.T) {
	s := defaults()
	s.Hosts = []string{"harvey.local", "other.example:8080"}
	e := startOn(t, "127.0.0.1", s)
	p := fmt.Sprint(e.port)
	for host, want := range map[string]int{
		"127.0.0.1:" + p:           200,
		"localhost:" + p:           200,
		"harvey.local:" + p:        200,
		"HARVEY.local:" + p:        200,
		"other.example:8080":       200,
		"harvey.local":             403,
		"harvey.local:1":           403,
		"other.example:" + p:       403,
		"other.example":            403,
		"evil.example:" + p:        403,
		"harvey.local.:" + p:       403,
		"xharvey.local:" + p:       403,
		"harvey.local:" + p + ",a": 403,
	} {
		if got := e.get("/search?q=tomatoes", "Host", host).status; got != want {
			t.Errorf("Host %q: %d, want %d", host, got, want)
		}
	}
}

func TestAnAddressOfTheMachineIsAnsweredWhenItIsTheOneListenedOnOrIsListed(t *testing.T) {
	ip := lanIP()
	if ip == "" {
		t.Skip("no non-loopback address on this machine to try")
	}
	bound := startOn(t, ip, defaults()) // bound to the address: its own address is a Host it answers
	if got := bound.getAt(ip, "/search?q=tomatoes").status; got != 200 {
		t.Errorf("listening on %s, a request for it: %d, want 200", ip, got)
	}
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", bound.port), time.Second)
	if err == nil {
		c.Close()
		t.Errorf("listening on %s must not answer on 127.0.0.1", ip)
	}
	wild := startOn(t, "0.0.0.0", defaults()) // wildcard: an IP is answered only when listed
	if got := wild.getAt(ip, "/search?q=tomatoes").status; got != 403 {
		t.Errorf("0.0.0.0, %s not listed: %d, want 403", ip, got)
	}
	if got := wild.getAt("127.0.0.1", "/search?q=tomatoes").status; got != 200 {
		t.Errorf("0.0.0.0, loopback: %d, want 200", got)
	}
	s := defaults()
	s.Hosts = []string{ip}
	listed := startOn(t, "0.0.0.0", s)
	if got := listed.getAt(ip, "/search?q=tomatoes").status; got != 200 {
		t.Errorf("0.0.0.0, %s listed: %d, want 200", ip, got)
	}
}

func TestForwardedHeadersFromAnotherMachineAreIgnored(t *testing.T) {
	ip := lanIP()
	if ip == "" {
		t.Skip("no non-loopback address on this machine to try")
	}
	s := defaults()
	s.Hosts = []string{ip}
	e := startOn(t, "0.0.0.0", s)
	body := must(t, e.getAt(ip, "/opensearch.xml", "X-Forwarded-Host", "evil.example", "X-Forwarded-Proto", "https"), 200).body
	for _, u := range searchTemplates(t, body) {
		if !strings.HasPrefix(u, fmt.Sprintf("http://%s:%d/", ip, e.port)) {
			t.Errorf("template %q followed a forwarded header from a peer that is not this machine", u)
		}
	}
}

func TestListenAddrRefusesAnAddressThisMachineDoesNotHave(t *testing.T) {
	if ln, err := server.ListenAddr("203.0.113.9", 0); err == nil {
		ln.Close()
		t.Error("an address of no interface here was bound")
	}
	if ln, err := server.ListenAddr("not an address", 0); err == nil {
		ln.Close()
		t.Error("a non-address was accepted")
	}
	ln, err := server.ListenAddr("127.0.0.1", 0)
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
}

func TestEveryInterfaceIsNotAHostNameAndIsNeverAnswered(t *testing.T) {
	e := startOn(t, "0.0.0.0", defaults())
	if got := e.get("/search?q=tomatoes", "Host", fmt.Sprintf("0.0.0.0:%d", e.port)).status; got != 403 {
		t.Errorf("Host 0.0.0.0:PORT on a wildcard listener: %d, want 403", got)
	}
}
