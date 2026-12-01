package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rsdoiel/cmarkfind"
	"github.com/rsdoiel/cmarkfind/corpus"
	"github.com/rsdoiel/cmarkfind/index"
)

/** DefaultIndexDir returns where the index lives when no directory is named:
 * the CMARKFIND_INDEX variable, else an index folder beside the corpus file.
 *
 * Parameters:
 *   dbFile (string) — the corpus file in use
 *
 * Returns:
 *   string — the directory
 *
 * Example:
 *   d := cli.DefaultIndexDir("/home/me/.local/share/cmarkfind/corpus.db") // ".../cmarkfind/index"
 */
func DefaultIndexDir(dbFile string) string { return corpus.DefaultIndexDir(dbFile) }

func (o *out) indexer(ctx context.Context, dbFile string, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("%w: indexer takes a verb (build, delete, download, reference, replace, refresh, validate, ignore, unignore, fields, robots, user-agent)", ErrUsage)
	}
	verb, args := args[0], args[1:]
	switch verb {
	case "build":
		return o.build(ctx, dbFile, args)
	case "delete":
		return o.deleteSet(ctx, dbFile, args)
	case "download":
		return o.indexAdd(ctx, dbFile, args, false)
	case "reference":
		return o.indexAdd(ctx, dbFile, args, true)
	case "replace":
		return o.indexReplace(ctx, dbFile, args)
	case "validate":
		return o.indexValidate(ctx, dbFile, args)
	case "refresh":
		return o.indexRefresh(ctx, dbFile, args)
	case "ignore":
		return o.setIgnore(ctx, dbFile, args, true)
	case "unignore":
		return o.setIgnore(ctx, dbFile, args, false)
	case "fields":
		return o.setFields(ctx, dbFile, args)
	case "robots", "user-agent":
		return o.fetchSetting(ctx, dbFile, verb, args)
	}
	return fmt.Errorf("%w: unknown indexer verb %q (build, delete, download, reference, replace, refresh, validate, ignore, unignore, fields, robots, user-agent)", ErrUsage, verb)
}

// indexSets resolves the optional SET argument of an indexer verb: the one set,
// or every set.
func indexSets(ctx context.Context, db *corpus.DB, verb string, args []string) ([]corpus.SetInfo, error) {
	if len(args) > 1 {
		return nil, fmt.Errorf("%w: indexer %s takes at most one SET", ErrUsage, verb)
	}
	sets, err := db.Sets(ctx)
	if err != nil || len(args) == 0 {
		return sets, err
	}
	site, err := db.ResolveSet(ctx, args[0])
	if err != nil {
		return nil, err
	}
	for _, s := range sets {
		if s.Name == site {
			return []corpus.SetInfo{s}, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", corpus.ErrNoSet, args[0])
}

func (o *out) indexValidate(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("indexer validate", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	sets, err := indexSets(ctx, db, "validate", fset.Args())
	if err != nil {
		return err
	}
	var first error
	rows := []map[string]any{}
	for _, s := range sets {
		verr := index.Verify(s.IndexDir)
		if verr != nil && first == nil {
			first = fmt.Errorf("%s: %w", s.Name, verr)
		}
		rows = append(rows, map[string]any{"name": s.Name, "path": s.IndexDir, "ok": verr == nil})
		if !o.json && verr == nil {
			fmt.Fprintf(o.stdout, "%s is sound\n", s.Name)
		}
	}
	if o.json {
		out, _ := json.Marshal(map[string]any{"indexes": rows})
		fmt.Fprintf(o.stdout, "%s\n", out)
	}
	return first
}

// ago says how long ago an RFC 3339 time was, in the one largest unit, as
// " (3 days ago)"; empty when the time does not parse.
func ago(stamp string) string {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return " (just now)"
	case d < time.Hour:
		return fmt.Sprintf(" (%d %s ago)", int(d.Minutes()), plural(int(d.Minutes()), "minute", "minutes"))
	case d < 48*time.Hour:
		return fmt.Sprintf(" (%d %s ago)", int(d.Hours()), plural(int(d.Hours()), "hour", "hours"))
	}
	return fmt.Sprintf(" (%d days ago)", int(d.Hours()/24))
}

// fetchSetting is indexer robots [on|off|default] and indexer user-agent
// [TEXT|default]: how a web build treats a site, kept in the corpus file. With a
// value it stores it; with none it shows what is in force.
func (o *out) fetchSetting(ctx context.Context, dbFile, name string, args []string) error {
	fset, j := flags("indexer "+name, o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() > 1 {
		return fmt.Errorf("%w: indexer %s takes at most one value", ErrUsage, name)
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	if fset.NArg() == 1 {
		if err := db.WriteFetchSetting(ctx, name, fset.Arg(0)); err != nil {
			if errors.Is(err, corpus.ErrBadFetchSetting) {
				return fmt.Errorf("%w: %w", ErrUsage, err)
			}
			return fmt.Errorf("%w: %w", ErrIO, err)
		}
	}
	s, stored, err := db.ReadFetchSettings(ctx)
	if err != nil {
		return err
	}
	if o.json {
		b, _ := json.Marshal(map[string]any{"name": name, "value": fetchValue(name, s), "stored": stored[name]})
		fmt.Fprintf(o.stdout, "%s\n", b)
		return nil
	}
	fmt.Fprintln(o.stdout, fetchLine(name, s, stored))
	return nil
}

// fetchValue is a fetch setting as JSON shows it.
func fetchValue(name string, s corpus.FetchSettings) any {
	if name == "robots" {
		return s.Robots
	}
	return userAgentOf(s)
}

// userAgentOf is the stored user-agent, or the program's own.
func userAgentOf(s corpus.FetchSettings) string {
	if s.UserAgent != "" {
		return s.UserAgent
	}
	return appName + "/" + cmarkfind.Version
}

func fetchLine(name string, s corpus.FetchSettings, stored map[string]bool) string {
	kind := "default"
	if stored[name] {
		kind = "stored"
	}
	v := userAgentOf(s)
	if name == "robots" {
		v = "off"
		if s.Robots {
			v = "on"
		}
	}
	return fmt.Sprintf("%s %s (%s)", name, v, kind)
}
