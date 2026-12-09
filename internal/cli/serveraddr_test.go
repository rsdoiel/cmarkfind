package cli

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Issue 5: the address and hosts settings through the verb.

func TestServerShowAndSetCarryAddressAndHosts(t *testing.T) {
	db := filled(t)
	show := do(t, onFile, db, "server", "show").out
	for _, want := range []string{"address 127.0.0.1 (default)", "hosts  (default)"} {
		if !strings.Contains(show, want) {
			t.Errorf("show lacks %q:\n%s", want, show)
		}
	}
	for _, c := range [][2]string{{"address", "0.0.0.0"}, {"hosts", "Harvey.local,harvey.lan"}} {
		if r := do(t, onFile, db, "server", "set", c[0], c[1]); r.code != 0 {
			t.Fatalf("set %s %s: %+v", c[0], c[1], r)
		}
	}
	show = do(t, onFile, db, "server", "show").out
	for _, want := range []string{"address 0.0.0.0 (stored)", "hosts harvey.local,harvey.lan (stored)", "info off (default)"} {
		if !strings.Contains(show, want) {
			t.Errorf("show lacks %q:\n%s", want, show)
		}
	}
	m := parseJSON(t, do(t, onFile, db, "server", "show", "-json").out)["settings"].(map[string]any)
	if a := m["address"].(map[string]any); a["value"] != "0.0.0.0" || a["stored"] != true {
		t.Errorf("address in JSON: %v", a)
	}
	if h, _ := m["hosts"].(map[string]any)["value"].([]any); len(h) != 2 || h[0] != "harvey.local" {
		t.Errorf("hosts in JSON: %v", m["hosts"])
	}
	for _, c := range [][2]string{{"address", "harvey.local"}, {"hosts", "a b"}} {
		if r := do(t, onFile, db, "server", "set", c[0], c[1]); r.code != 2 {
			t.Errorf("set %s %q: exit %d, want 2", c[0], c[1], r.code)
		}
	}
}

func TestServerListensOnTheStoredAddressAndWarnsThatItIsOpenToTheNetwork(t *testing.T) {
	db := filled(t)
	do(t, onFile, db, "server", "set", "address", "0.0.0.0")
	do(t, onFile, db, "server", "set", "port", "0")
	o, e := &syncBuf{}, &syncBuf{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- RunContext(ctx, configured(t, []string{onFile, db, "server"}), o, e) }()
	waitFor(t, func() bool { return strings.Contains(o.String(), "listening on http://0.0.0.0:") })
	cancel()
	<-done
	if !strings.Contains(e.String(), "not only this machine") || !strings.Contains(e.String(), "no login") {
		t.Errorf("no warning that the service is open to the network:\n%s", e)
	}
}

func TestServerOnLoopbackSaysNothingAboutTheNetwork(t *testing.T) {
	db := filled(t)
	s := runServer(t, onFile, db, "server", "port", "0")
	s.stop()
	if strings.Contains(s.stderr.String(), "no login") {
		t.Errorf("a loopback server warned about the network:\n%s", s.stderr)
	}
}

func TestServerExitsWhenTheAddressIsNotOneOfThisMachine(t *testing.T) {
	db := filled(t)
	do(t, onFile, db, "server", "set", "address", "203.0.113.9")
	o, e := &syncBuf{}, &syncBuf{}
	if code := RunContext(context.Background(), configured(t, []string{onFile, db, "server", "port", "0"}), o, e); code != 73 {
		t.Errorf("an address of no interface here: exit %d, want 73\n%s", code, e)
	}
	if strings.Contains(o.String(), "listening") || !strings.Contains(e.String(), "203.0.113.9") {
		t.Errorf("stdout %q stderr %q", o, e)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 1000; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting")
}
