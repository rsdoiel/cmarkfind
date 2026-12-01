package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/rsdoiel/cmarkfind/corpus"
	"github.com/rsdoiel/cmarkfind/index"
)

// set is the verb for the settings of an index set: ignore, unignore, fields. An
// index set is one site instance, made by indexer build and removed by indexer delete.
func (o *out) set(ctx context.Context, dbFile string, args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("%w: set takes ignore, unignore or fields", ErrUsage)
	}
	sub, args := args[0], args[1:]
	switch sub {
	case "ignore":
		return o.setIgnore(ctx, dbFile, args, true)
	case "unignore":
		return o.setIgnore(ctx, dbFile, args, false)
	case "fields":
		return o.setFields(ctx, dbFile, args)
	}
	return fmt.Errorf("%w: unknown set verb %q (ignore, unignore, fields)", ErrUsage, sub)
}

func (o *out) setList(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("list", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() != 0 {
		return fmt.Errorf("%w: list takes at most one INDEX-SET", ErrUsage)
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	sets, err := db.Sets(ctx)
	if err != nil {
		return err
	}
	var size int64
	if fi, err := os.Stat(dbFile); err == nil {
		size = fi.Size()
	}
	if o.json {
		rows := make([]map[string]any, 0, len(sets))
		for _, s := range sets {
			row := map[string]any{"name": s.Name, "source": s.Source, "pages": s.Pages, "ignored": s.Ignored, "built": s.Built}
			if _, err := o.indexFacts(ctx, db, s, row); err != nil { // one damaged index does not hide the others
				row["index_error"] = err.Error()
			}
			rows = append(rows, row)
		}
		b, _ := json.Marshal(map[string]any{"sets": rows, "file": map[string]any{"path": dbFile, "bytes": size, "schema_version": corpus.SchemaVersion}})
		fmt.Fprintf(o.stdout, "%s\n", b)
		return nil
	}
	for _, s := range sets {
		state := ""
		if s.Ignored {
			state = ", ignored"
		}
		fmt.Fprintf(o.stdout, "%s  %s, %d %s%s\n", s.Name, kindWord(s.Source), s.Pages, plural(s.Pages, "page", "pages"), state)
	}
	fmt.Fprintf(o.stdout, "file %s, %d bytes, schema %d\n", dbFile, size, corpus.SchemaVersion)
	return nil
}

// indexFacts adds to row what the set's index says about itself (generation,
// chunks, when it was built, the words it holds without positions, the pages
// left out for size and, for a downloaded or referenced set, where it came
// from) and returns the same facts as lines of text.
func (o *out) indexFacts(ctx context.Context, db *corpus.DB, s corpus.SetInfo, row map[string]any) ([]string, error) {
	row["document_only"], row["not_indexed"] = s.DocumentOnly, s.NotIndexed
	ix, err := index.Open(s.IndexDir)
	if err != nil && !index.IsMissing(err) {
		return nil, fmt.Errorf("%s: %w", s.Name, err)
	}
	var lines []string
	if err == nil {
		row["generation"], row["chunks"], row["built_at"] = ix.Generation(), ix.Chunks(), ix.Built()
		lines = append(lines, fmt.Sprintf("generation %d\nchunks %d\nbuilt at %s", ix.Generation(), ix.Chunks(), ix.Built()))
	}
	if s.Source != "local" {
		if ri, err := db.RemoteInfoOf(ctx, s.Name); err == nil {
			row["manifest"], row["checked_at"] = ri.Manifest, ri.CheckedAt
			lines = append(lines, fmt.Sprintf("manifest %s\nchecked %s%s", ri.Manifest, ri.CheckedAt, ago(ri.CheckedAt)))
		}
	}
	if len(s.DocumentOnly) > 0 {
		lines = append(lines, fmt.Sprintf("document-only %d  %s", len(s.DocumentOnly), strings.Join(s.DocumentOnly, " ")))
	}
	if len(s.NotIndexed) > 0 {
		lines = append(lines, fmt.Sprintf("not indexed %d  %s", len(s.NotIndexed), strings.Join(s.NotIndexed, " ")))
	}
	return lines, nil
}

// oneSet resolves the single SET argument of a set verb.
func (o *out) oneSet(ctx context.Context, db *corpus.DB, verb string, rest []string) (string, error) {
	if len(rest) != 1 {
		return "", fmt.Errorf("%w: %s takes one SET", ErrUsage, verb)
	}
	return db.ResolveSet(ctx, rest[0])
}

func (o *out) setShow(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("list", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() != 1 {
		return fmt.Errorf("%w: list takes at most one INDEX-SET", ErrUsage)
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	site, err := db.ResolveSet(ctx, fset.Arg(0))
	if err != nil {
		return err
	}
	sets, err := db.Sets(ctx)
	if err != nil {
		return err
	}
	for _, s := range sets {
		if s.Name != site {
			continue
		}
		fields := "default"
		if s.Fields != "" {
			fields = "custom"
		}
		mp, merr := db.FieldMapping(ctx, s.Name)
		if merr != nil {
			return merr
		}
		if o.json {
			m := map[string]any{"name": s.Name, "source": s.Source, "pages": s.Pages, "ignored": s.Ignored,
				"fields": fields, "fields_version": s.FieldsVersion, "index": s.IndexDir, "built": s.Built, "facets": facetDefsJSON(mp)}
			if s.Root != "" {
				m["root"] = s.Root
			}
			if _, err := o.indexFacts(ctx, db, s, m); err != nil {
				return err
			}
			b, _ := json.Marshal(m)
			fmt.Fprintf(o.stdout, "%s\n", b)
			return nil
		}
		fmt.Fprintf(o.stdout, "name %s\nsource %s\npages %d\nignored %t\nfields %s\nindex %s\nbuilt %t\n", s.Name, kindWord(s.Source), s.Pages, s.Ignored, fields, s.IndexDir, s.Built)
		if s.Root != "" {
			fmt.Fprintf(o.stdout, "root %s\n", s.Root)
		}
		var fl []string
		for _, f := range mp.Facets() {
			fl = append(fl, fmt.Sprintf("%s (%s)", f.Label, f.Field))
		}
		if len(fl) == 0 {
			fl = []string{"none"}
		}
		fmt.Fprintf(o.stdout, "facets %s\n", strings.Join(fl, ", "))
		lines, err := o.indexFacts(ctx, db, s, map[string]any{})
		if err != nil {
			return err
		}
		for _, l := range lines {
			fmt.Fprintf(o.stdout, "%s\n", l)
		}
		return nil
	}
	return fmt.Errorf("%w: %s", corpus.ErrNoSet, fset.Arg(0))
}

func (o *out) setIgnore(ctx context.Context, dbFile string, args []string, ignore bool) error {
	verb := "set ignore"
	if !ignore {
		verb = "set unignore"
	}
	fset, j := flags(verb, o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	site, err := o.oneSet(ctx, db, verb, fset.Args())
	if err != nil {
		return err
	}
	if err := db.IgnoreSet(ctx, site, ignore); err != nil {
		return err
	}
	if o.json {
		b, _ := json.Marshal(map[string]any{"name": site, "ignored": ignore})
		fmt.Fprintf(o.stdout, "%s\n", b)
	} else if ignore {
		fmt.Fprintf(o.stdout, "ignoring %s in search\n", site)
	} else {
		fmt.Fprintf(o.stdout, "searching %s again\n", site)
	}
	return nil
}

// setFields shows how a set reads front matter, assigns roles to fields, or
// with -reset returns the set to the default mapping.
func (o *out) setFields(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("set fields", o)
	reset := fset.Bool("reset", false, "")
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() == 0 {
		return fmt.Errorf("%w: set fields takes a SET", ErrUsage)
	}
	if *reset && fset.NArg() > 1 {
		return fmt.Errorf("%w: -reset takes only a SET", ErrUsage)
	}
	db, err := openExisting(dbFile)
	if err != nil {
		return err
	}
	defer db.Close()
	site, err := db.ResolveSet(ctx, fset.Arg(0))
	if err != nil {
		return err
	}
	switch {
	case *reset:
		err = db.SetFields(ctx, site, 0, "")
	case fset.NArg() > 1:
		err = db.AssignFields(ctx, site, fset.Args()[1:])
	}
	if errors.Is(err, corpus.ErrRemoteSet) {
		return fmt.Errorf("%w: %v; its field mapping is the publisher's", ErrUsage, err)
	}
	if err != nil {
		return err
	}
	if *reset || fset.NArg() > 1 {
		o.note("the new field mapping is used by the next indexer build of %s", site)
	}
	m, err := db.FieldMapping(ctx, site)
	if err != nil {
		return err
	}
	if o.json {
		fields := map[string][]string{}
		for _, f := range m.Fields() {
			fields[f] = m.Roles(f)
		}
		b, _ := json.Marshal(map[string]any{"name": site, "fields": fields, "facets": facetDefsJSON(m)})
		fmt.Fprintf(o.stdout, "%s\n", b)
		return nil
	}
	for _, f := range m.Fields() {
		line := fmt.Sprintf("%-14s %s", f, strings.Join(m.Roles(f), ","))
		if l := m.Label(f); l != "" {
			line += fmt.Sprintf(" %q", l)
		}
		fmt.Fprintln(o.stdout, line)
	}
	return nil
}

// facetDefsJSON lists a mapping's facets for JSON: the field, its label and
// whether it is a facet of years.
func facetDefsJSON(m *corpus.Mapping) []map[string]any {
	out := []map[string]any{}
	for _, f := range m.Facets() {
		out = append(out, map[string]any{"field": f.Field, "label": f.Label, "date": f.Date})
	}
	return out
}

// list is the verb that lists the index sets, or shows one: list [INDEX-SET].
func (o *out) list(ctx context.Context, dbFile string, args []string) error {
	fset, j := flags("list", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	switch fset.NArg() {
	case 0:
		return o.setList(ctx, dbFile, args)
	case 1:
		return o.setShow(ctx, dbFile, args)
	}
	return fmt.Errorf("%w: list takes at most one INDEX-SET", ErrUsage)
}

// kindWord is the word a person reads for how an index set came to be: built
// here, downloaded (a mirror) or referenced. The stored and JSON names stay
// local, mirror and reference.
func kindWord(source string) string {
	switch source {
	case "local":
		return "built"
	case "mirror":
		return "downloaded"
	case "reference":
		return "referenced"
	}
	return source
}
