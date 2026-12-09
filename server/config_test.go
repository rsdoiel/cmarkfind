package server_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind/corpus"
	"github.com/rsdoiel/cmarkfind/server"
)

func cfg(m map[string]string) corpus.Config {
	return corpus.Config{File: "/w/cmarkfind.yaml", Server: m}
}

func TestConfigSettingsDefaultsAndStored(t *testing.T) {
	s, stored, err := server.ConfigSettings(cfg(nil))
	if err != nil || !reflect.DeepEqual(s, server.Defaults()) || len(stored) != 0 {
		t.Fatalf("%#v %v %v", s, stored, err)
	}
	s, stored, err = server.ConfigSettings(cfg(map[string]string{"port": "9000", "hosts": "Harvey.Local", "results": "10"}))
	if err != nil || s.Port != 9000 || s.Results != 10 || !reflect.DeepEqual(s.Hosts, []string{"harvey.local"}) || !stored["port"] || stored["title"] {
		t.Errorf("%#v %v %v", s, stored, err)
	}
}

// yaml's true and false mean on and off.
func TestConfigSettingsInfo(t *testing.T) {
	for _, tc := range []struct {
		m    map[string]string
		info bool
	}{
		{map[string]string{"address": "0.0.0.0"}, false},
		{map[string]string{"address": "0.0.0.0", "info": "on"}, true},
		{map[string]string{"address": "0.0.0.0", "info": "true"}, true},
		{map[string]string{"info": "false"}, false},
		{map[string]string{"address": "::1"}, true},
	} {
		s, _, err := server.ConfigSettings(cfg(tc.m))
		if err != nil || s.Info != tc.info {
			t.Errorf("%v: info %v, %v", tc.m, s.Info, err)
		}
	}
}

func TestConfigSettingsRefusesUnknownKeysAndBadValues(t *testing.T) {
	for k, v := range map[string]string{"prot": "1", "port": "70000", "address": "harvey.local", "results": "0", "info": "yes please", "title": "", "hosts": "a/b"} {
		_, _, err := server.ConfigSettings(cfg(map[string]string{k: v}))
		if !errors.Is(err, corpus.ErrConfig) || !strings.Contains(err.Error(), "/w/cmarkfind.yaml") || !strings.Contains(err.Error(), k) {
			t.Errorf("%s=%q: %v", k, v, err)
		}
	}
}

func TestEveryBadSettingIsRefused(t *testing.T) {
	for _, c := range [][2]string{
		{"port", "-1"}, {"port", "65536"}, {"port", "abc"}, {"port", ""}, {"port", "80.5"},
		{"address", "harvey.local"}, {"address", ""}, {"address", "256.1.1.1"}, {"address", "1.2.3.4:80"}, {"address", "fe80::1%eth0"}, {"address", " 1.2.3.4"}, {"address", "localhost"}, {"address", "1.2.3"},
		{"hosts", "a b"}, {"hosts", "a/b"}, {"hosts", "a,,b"}, {"hosts", `evil"`}, {"hosts", "user@x"}, {"hosts", "."}, {"hosts", "-a"}, {"hosts", "a.example:0x1"}, {"hosts", "a:99999"}, {"hosts", strings.Repeat("h,", 16) + "h"}, {"hosts", "名前"},
		{"concurrency", "0"}, {"concurrency", "257"}, {"concurrency", "-2"}, {"concurrency", "many"},
		{"results", "0"}, {"results", "1001"}, {"results", "-1"}, {"results", "lots"},
		{"css", "ftp://x/a.css"}, {"css", "//x/a.css"}, {"css", "style.css"}, {"css", "https://x.example/a.css\n"}, {"css", "javascript:alert(1)"}, {"css", "https://"}, {"css", "/" + strings.Repeat("a", 2048)},
		{"info", "yes"}, {"info", ""}, {"info", "ON "}, {"info", "1"},
		{"title", ""}, {"title", "seventeen chars!!"}, {"title", `say "hi"`}, {"title", "it's"}, {"title", `a\b`}, {"title", "<b>x</b>"},
		{"title", "a&b"}, {"title", "café"}, {"title", " wren"}, {"title", "wren "}, {"title", "wren\nnotes"}, {"title", "wren\tnotes"}, {"title", "名前"},
		{"colour", "red"}, {"", "x"}, {"Port", "9000"},
	} {
		if _, _, err := server.ConfigSettings(cfg(map[string]string{c[0]: c[1]})); !errors.Is(err, corpus.ErrConfig) {
			t.Errorf("%q = %q: %v", c[0], c[1], err)
		}
	}
}

func TestGoodSettingsAreTakenAndNormalized(t *testing.T) {
	for _, v := range []string{"0.0.0.0", "192.168.86.24", "127.0.0.1", "::1", "::"} {
		if s, _, err := server.ConfigSettings(cfg(map[string]string{"address": v})); err != nil || s.Address != v {
			t.Errorf("address %q: %q %v", v, s.Address, err)
		}
	}
	s, _, err := server.ConfigSettings(cfg(map[string]string{"hosts": "Harvey.Local, harvey.lan,192.168.86.24,harvey.local:8080"}))
	if got := strings.Join(s.Hosts, "|"); err != nil || got != "harvey.local|harvey.lan|192.168.86.24|harvey.local:8080" {
		t.Errorf("hosts %q %v", got, err)
	}
	for _, title := range []string{"a", "wren", "wren notes", "wren.local:8900", "doiel/notes (1)", "Lab-3_b, c@d", "1234567890123456"} {
		if s, _, err := server.ConfigSettings(cfg(map[string]string{"title": title})); err != nil || s.Title != title {
			t.Errorf("title %q: %q %v", title, s.Title, err)
		}
	}
	if s, given, err := server.ConfigSettings(cfg(map[string]string{"port": "0"})); err != nil || s.Port != 0 || !given["port"] {
		t.Errorf("port 0: %+v %v", s, err)
	}
}

// The file init writes gives the defaults, and names every setting.
func TestTheStartingFileIsTheDefaults(t *testing.T) {
	d := t.TempDir()
	p, written, err := corpus.WriteConfig(d)
	if err != nil || !written {
		t.Fatal(p, written, err)
	}
	c, err := corpus.ReadConfig(d)
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := server.ConfigSettings(c)
	if err != nil || !reflect.DeepEqual(s, server.Defaults()) || c.IndexFile != filepath.Join(d, "index.db") || c.IndexDir != filepath.Join(d, "index") {
		t.Errorf("%#v %#v %v", c, s, err)
	}
	if _, set := c.Server["info"]; set {
		t.Error("info is written, so it would not follow the address")
	}
	data, _ := os.ReadFile(p)
	for _, name := range server.SettingNames {
		if !strings.Contains(string(data), " "+name+":") {
			t.Errorf("the file does not mention %s", name)
		}
	}
}
