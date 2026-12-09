package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"syscall"

	"github.com/rsdoiel/cmarkfind"
	"github.com/rsdoiel/cmarkfind/corpus"
	"github.com/rsdoiel/cmarkfind/server"
)

// serverVersion is what the server's /version says.
func serverVersion() server.Version {
	return server.Version{Name: appName, Version: cmarkfind.Version, ReleaseDate: cmarkfind.ReleaseDate, Hash: cmarkfind.ReleaseHash}
}

/** serverVerb is `server`: the loopback search service (DR-0018). Bare `server`
 * runs it on the settings of cmarkfind.yaml; `server port N` runs it once on
 * port N; `server show` lists the settings.
 */
func (o *out) serverVerb(ctx context.Context, dbFile string, args []string) error {
	sub := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "":
		return o.serverRun(ctx, dbFile, args, -1)
	case "port":
		return o.serverRun(ctx, dbFile, args, 0)
	case "set":
		return fmt.Errorf("%w: there is no server set verb; settings are under server: in cmarkfind.yaml (cmarkfind init writes it)", ErrUsage)
	case "show":
		return o.serverShow(args)
	}
	return fmt.Errorf("%w: unknown server verb %q (port, show)", ErrUsage, sub)
}

// settingFrom says where each of the file's settings came from.
func settingFrom(given map[string]bool) map[string]string {
	from := map[string]string{}
	for _, n := range server.SettingNames {
		from[n] = "default"
		if given[n] {
			from[n] = "file"
		}
	}
	return from
}

func settingText(name string, s server.Settings) string {
	switch name {
	case "port":
		return strconv.Itoa(s.Port)
	case "address":
		return s.Address
	case "hosts":
		return strings.Join(s.Hosts, ",")
	case "concurrency":
		return strconv.Itoa(s.Concurrency)
	case "results":
		return strconv.Itoa(s.Results)
	case "css":
		return s.CSS
	case "title":
		return s.Title
	}
	if s.Info {
		return "on"
	}
	return "off"
}

func settingValue(name string, s server.Settings) any {
	switch name {
	case "port":
		return s.Port
	case "address":
		return s.Address
	case "hosts":
		if s.Hosts == nil {
			return []string{}
		}
		return s.Hosts
	case "concurrency":
		return s.Concurrency
	case "results":
		return s.Results
	case "css":
		return s.CSS
	case "title":
		return s.Title
	}
	return s.Info
}

// serverShow lists the configuration in force. It opens no index file, so a
// service can be set up before it has one.
func (o *out) serverShow(args []string) error {
	fset, j := flags("server show", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() != 0 {
		return fmt.Errorf("%w: server show takes no arguments", ErrUsage)
	}
	s, given, err := server.ConfigSettings(o.cfg)
	if err != nil {
		return err
	}
	from := settingFrom(given)
	c := o.cfg
	if o.json {
		m := map[string]any{}
		for _, n := range server.SettingNames {
			m[n] = map[string]any{"value": settingValue(n, s), "from": from[n]}
		}
		b, err := json.Marshal(map[string]any{
			"config_file": map[string]any{"path": c.File, "found": c.Found, "from": c.From},
			"index_file":  map[string]any{"path": c.IndexFile, "from": c.From},
			"index_dir":   c.IndexDir,
			"settings":    m,
		})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(o.stdout, "%s\n", b)
		return err
	}
	missing := ""
	if !c.Found {
		missing = " (not there, so the defaults)"
	}
	fmt.Fprintf(o.stdout, "configuration file %s%s\n", c.File, missing)
	fmt.Fprintf(o.stdout, "index file %s (from %s)\n", c.IndexFile, c.From)
	fmt.Fprintf(o.stdout, "index directory %s\n", c.IndexDir)
	for _, n := range server.SettingNames {
		fmt.Fprintf(o.stdout, "%s %s (%s)\n", n, settingText(n, s), from[n])
	}
	return nil
}

// serverRun runs the service on the settings of the configuration file; with
// mode 0 (the `server port N` form) the port is the verb's argument.
func (o *out) serverRun(ctx context.Context, dbFile string, args []string, mode int) error {
	name := "server"
	if mode == 0 {
		name = "server port"
	}
	fset, j := flags(name, o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	port := -1
	if mode == 0 {
		if fset.NArg() != 1 {
			return fmt.Errorf("%w: server port takes one number from 0 to 65535 (0 is a free port)", ErrUsage)
		}
		n, err := strconv.Atoi(fset.Arg(0))
		if err != nil || n < 0 || n > 65535 || strings.HasPrefix(fset.Arg(0), "+") {
			return fmt.Errorf("%w: %q is not a port from 0 to 65535", ErrUsage, fset.Arg(0))
		}
		port = n
	} else if fset.NArg() != 0 {
		return fmt.Errorf("%w: server takes no arguments; server port N runs it on one port", ErrUsage)
	}
	db, err := o.openExisting()
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetClient(o.pacedClient(ctx, dbFile)) // one pace for all the server's searches
	settings, given, err := server.ConfigSettings(o.cfg)
	if err != nil {
		return err
	}
	from := settingFrom(given)
	if port < 0 {
		port = settings.Port
	} else {
		settings.Port, from["port"] = port, "command line"
	}
	ln, err := server.ListenAddr(settings.Address, port)
	if err != nil {
		if errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) {
			return fmt.Errorf("%w: %s port %d: %w", errPermission, settings.Address, port, err)
		}
		return fmt.Errorf("%w: %s port %d: %w", ErrCantCreate, settings.Address, port, err)
	}
	defer ln.Close()
	if ip := ln.Addr().(*net.TCPAddr).IP; !ip.IsLoopback() {
		fmt.Fprintf(o.stderr, "%s: warning: listening on %s, so not only this machine can search: there is no login and no TLS; keep it inside a network you trust\n", appName, ip)
	}
	if n, err := needBuild(ctx, db); err == nil && n > 0 {
		verb := "index sets have no current index and are"
		if n == 1 {
			verb = "index set has no current index and is"
		}
		fmt.Fprintf(o.stderr, "%s: warning: %d %s left out of searches; any cmarkfind search builds them\n", appName, n, verb)
	}
	srv := server.New(db, settings, serverVersion())
	srv.From = from
	srv.Log = o.stderr
	url := "http://" + ln.Addr().String() + "/"
	if o.json {
		b, _ := json.Marshal(map[string]any{"url": url, "port": ln.Addr().(*net.TCPAddr).Port})
		fmt.Fprintf(o.stdout, "%s\n", b)
	} else {
		fmt.Fprintf(o.stdout, "listening on %s\n", url)
	}
	return srv.Serve(ctx, ln)
}

// needBuild counts the sets built here that have no index to read.
func needBuild(ctx context.Context, db *corpus.DB) (int, error) {
	sets, err := db.Sets(ctx)
	n := 0
	for _, s := range sets {
		if s.Source == "local" && !s.Built {
			n++
		}
	}
	return n, err
}
