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
