package cli

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Issue 5: the address setting through the verb.

func TestServerListensOnTheFilesAddressAndWarnsThatItIsOpenToTheNetwork(t *testing.T) {
	db := filled(t)
	serverIs(t, "address: 0.0.0.0", "port: 0")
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
	serverIs(t, "address: 203.0.113.9")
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
