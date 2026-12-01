package corpus

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/rsdoiel/markdownweb/page"
	"github.com/rsdoiel/markdownweb/toc"
)

const richPage = `---
title: Rich page
abstract: A short abstract.
author: R. S. Doiel
keywords: [Go, Oberon]
tags: "one, two"
year: 2026
draft: false
datePublished: 2026-11-27
nested:
  deeper: dropped
list_of_maps:
  - a: b
---
The body.
`

func frontMatterOf(t *testing.T, text string) map[string]any {
	t.Helper()
	pg, err := page.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	raw := newSetPage("https://example.org/x.md", "", pg, "h").meta
	if raw == "" {
		t.Fatalf("no meta")
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("meta %q: %v", raw, err)
	}
	return m
}

// A built page carries its front matter: strings stay strings, numbers,
// booleans and YAML dates are their text, a list is a list of such strings and
// anything deeper is dropped. No front matter is {}.
func TestAPageKeepsItsFrontMatterAsJSON(t *testing.T) {
	m := frontMatterOf(t, richPage)
	want := map[string]any{
		"title": "Rich page", "abstract": "A short abstract.", "author": "R. S. Doiel",
		"keywords": []any{"Go", "Oberon"}, "tags": "one, two", "year": "2026", "draft": "false", "datePublished": "2026-11-27",
	}
	for k, v := range want {
		if got := m[k]; strings.Join(strs(got), "|") != strings.Join(strs(v), "|") {
			t.Errorf("%s = %v, want %v", k, got, v)
		}
	}
	if _, ok := m["nested"]; ok {
		t.Error("a nested map was kept")
	}
	if _, ok := m["list_of_maps"]; ok {
		t.Error("a list of maps was kept")
	}
	if got := frontMatterOf(t, "# Plain\n\nNo header.\n"); len(got) != 0 {
		t.Errorf("no front matter is {}, got %v", got)
	}
}

func strs(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			out = append(out, e.(string))
		}
		return out
	}
	return nil
}

// abstract stands in for description when a page has no description.
func TestAbstractIsTheDescriptionWhenThereIsNone(t *testing.T) {
	for text, want := range map[string]string{
		"---\nabstract: From the abstract.\n---\nbody\n":                           "From the abstract.",
		"---\ndescription: From the description.\nabstract: Ignored.\n---\nbody\n": "From the description.",
	} {
		pg, err := page.Parse([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		if got := newSetPage("https://example.org/a.md", "", pg, "h").description; got != want {
			t.Errorf("description %q, want %q", got, want)
		}
	}
}

// ---- the mapping ----

func fieldsSet(t *testing.T) (*DB, string) {
	t.Helper()
	t.Setenv("CMARKFIND_INDEX", "")
	db, _ := open(t)
	root := hostFolder(t, "a.example", map[string]string{"a.md": "---\ndate: 2026-11-27\nauthor: Ann\n---\nalpha\n"})
	fill(t, db, root)
	return db, root
}

func TestTheDefaultMappingMakesKeywordsAndAuthorFieldedAndTheDateFieldsDatesAndNothingAFacet(t *testing.T) {
	db, site := fieldsSet(t)
	m, err := db.FieldMapping(context.Background(), site)
	if err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{
		"keywords": "fielded", "author": "fielded",
		"date": "date", "datepublished": "date", "datecreated": "date", "datemodified": "date", "pubdate": "date", "created": "date",
		"title": "built-in", "description": "built-in", "body": "built-in",
	} {
		if got := strings.Join(m.Roles(field), ","); got != want {
			t.Errorf("%s: %q, want %q", field, got, want)
		}
	}
	if got := m.Roles("tags"); len(got) != 0 {
		t.Errorf("tags is unmapped by default, got %v", got)
	}
	f := m.Fields()
	if !sort.StringsAreSorted(f) || len(f) != 11 {
		t.Errorf("fields %v", f)
	}
}

func TestAssignmentsOverrideTheDefaultAndNoneTurnsAFieldOff(t *testing.T) {
	db, site := fieldsSet(t)
	ctx := context.Background()
	if err := db.AssignFields(ctx, site, []string{"tags=facet,fielded", "Author=text", "keywords=none", "x-field=date,text"}); err != nil {
		t.Fatal(err)
	}
	m, _ := db.FieldMapping(ctx, site)
	for field, want := range map[string]string{
		"tags": "facet,fielded", "author": "text", "keywords": "", "x-field": "date,text", "datepublished": "date",
	} {
		if got := strings.Join(m.Roles(field), ","); got != want {
			t.Errorf("%s: %q, want %q", field, got, want)
		}
	}
	// roles come out in the order facet, fielded, date, text whatever order they went in
	db.AssignFields(ctx, site, []string{"tags=text,fielded,facet,date"})
	m, _ = db.FieldMapping(ctx, site)
	if got := strings.Join(m.Roles("tags"), ","); got != "facet,fielded,date,text" {
		t.Errorf("tags %q", got)
	}
	// FIELD= with no role is the same as none
	db.AssignFields(ctx, site, []string{"author="})
	if m, _ = db.FieldMapping(ctx, site); len(m.Roles("author")) != 0 {
		t.Errorf("author %v", m.Roles("author"))
	}
	// reset: no overrides at all
	if err := db.SetFields(ctx, site, 0, ""); err != nil {
		t.Fatal(err)
	}
	if m, _ = db.FieldMapping(ctx, site); strings.Join(m.Roles("author"), ",") != "fielded" || len(m.Roles("tags")) != 0 {
		t.Errorf("after reset: author %v tags %v", m.Roles("author"), m.Roles("tags"))
	}
}

func TestABadRoleOrFieldNameOrABuiltInFieldIsRefusedAndChangesNothing(t *testing.T) {
	db, site := fieldsSet(t)
	ctx := context.Background()
	for _, bad := range [][]string{
		{"author=facets"}, {"=facet"}, {"no equals sign"}, {"bad name=facet"}, {"a/b=facet"},
		{"title=facet"}, {"description=text"}, {"body=none"}, {"abstract=facet"},
		{"author=facet", "keywords=wrong"}, // the first is not applied either
	} {
		if err := db.AssignFields(ctx, site, bad); !errors.Is(err, ErrBadFieldMapping) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	m, _ := db.FieldMapping(ctx, site)
	if got := strings.Join(m.Roles("author"), ","); got != "fielded" {
		t.Errorf("a refused assignment changed author to %q", got)
	}
	if err := db.AssignFields(ctx, "https://nowhere.example/", []string{"a=facet"}); !errors.Is(err, ErrNoSet) {
		t.Errorf("an unknown set: %v", err)
	}
}

// The mapping changes the set's input, so the next build replaces its index; the
// same assignment again changes nothing.
func TestAChangedMappingRebuildsTheSetAndTheSameOneAgainDoesNot(t *testing.T) {
	db, site := fieldsSet(t)
	ctx := context.Background()
	built := func() int { b, _ := rebuildAll(ctx, db); return b.Built }
	if built() != 0 {
		t.Fatal("a fresh set needs no build")
	}
	db.AssignFields(ctx, site, []string{"tags=facet"})
	if built() != 1 {
		t.Error("a changed mapping did not rebuild")
	}
	db.AssignFields(ctx, site, []string{"tags=facet"})
	if built() != 0 {
		t.Error("the same assignment rebuilt")
	}
}

// ---- dates ----

// An unparsable date is warned about once per page and field and leaves the
// page found by its text; nothing else changes.
func TestAnUnparsableDateIsWarnedAboutAtBuildAndTheErrorIsNil(t *testing.T) {
	t.Setenv("CMARKFIND_INDEX", "")
	db, _ := open(t)
	root := hostFolder(t, "a.example", map[string]string{
		"good.md": "---\ndatePublished: 2026-11-27\n---\nzebra good\n",
		"bad.md":  "---\ndatePublished: sometime last week\ncreated: 2026-13-45\n---\nzebra bad\n",
		"none.md": "zebra none\n",
	})
	if _, err := db.FillLocal(context.Background(), root, toc.Limits{}); err != nil {
		t.Fatal(err)
	}
	w := db.IndexWarnings()
	text := strings.Join(w, "\n")
	for _, want := range []string{"https://a.example/bad.md", "datepublished", "sometime last week", "created", "2026-13-45", "2 dates"} {
		if !strings.Contains(text, want) {
			t.Errorf("warnings lack %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "good.md") || strings.Contains(text, "none.md") {
		t.Errorf("a good or absent date was warned about:\n%s", text)
	}
	if n := len(search(t, db, "zebra").Hits); n != 3 {
		t.Errorf("the pages are found by their text: %d hits", n)
	}
	if _, err := os.Stat(filepath.Join(setDirOf(t, db), "manifest.json")); err != nil {
		t.Errorf("the index was built: %v", err)
	}
	// the next build of an unchanged set says nothing
	rebuildAll(context.Background(), db)
	if w := db.IndexWarnings(); len(w) != 0 {
		t.Errorf("a build that built nothing warned: %q", w)
	}
}

func TestNoFieldIsAFacetByDefault(t *testing.T) {
	db, site := fieldsSet(t)
	m, _ := db.FieldMapping(context.Background(), site)
	if f := m.Facets(); len(f) != 0 {
		t.Errorf("facets by default: %v", f)
	}
}

// FIELD=ROLE[,ROLE]...[,LABEL]: the label is the last item, quoted when it is
// more than one word, and only a facet has one. With none given it is the field's
// name as typed.
func TestAFacetHasALabelFromTheAssignmentOrTheFieldNameAsTyped(t *testing.T) {
	db, site := fieldsSet(t)
	ctx := context.Background()
	if err := db.AssignFields(ctx, site, []string{
		`datePublished=date,facet,"Pub Date"`,
		"keywords=facet,fielded,Topics",
		"author=facet,fielded",
		"DateCreated=date,facet",
		`x=facet,"a, b"`,
	}); err != nil {
		t.Fatal(err)
	}
	m, _ := db.FieldMapping(ctx, site)
	want := map[string]string{"datepublished": "Pub Date", "keywords": "Topics", "author": "author", "datecreated": "DateCreated", "x": "a, b"}
	for field, label := range want {
		if got := m.Label(field); got != label {
			t.Errorf("label of %s = %q, want %q", field, got, label)
		}
	}
	if got := strings.Join(m.Roles("datepublished"), ","); got != "facet,date" {
		t.Errorf("roles %q", got)
	}
	var facets []string
	for _, f := range m.Facets() {
		facets = append(facets, f.Field+"="+f.Label)
	}
	sort.Strings(facets)
	if got := strings.Join(facets, "|"); got != "author=author|datecreated=DateCreated|datepublished=Pub Date|keywords=Topics|x=a, b" {
		t.Errorf("facets %s", got)
	}
	if f := m.Facets(); !f[0].Date && f[0].Field == "datecreated" {
		t.Errorf("a date facet says so: %+v", f[0])
	}
	// a label is dropped with the facet role, and a reset clears them all
	db.AssignFields(ctx, site, []string{"keywords=fielded"})
	if m, _ = db.FieldMapping(ctx, site); m.Label("keywords") != "" || len(m.Facets()) != 4 {
		t.Errorf("keywords is no facet now: %q %v", m.Label("keywords"), m.Facets())
	}
	db.SetFields(ctx, site, 0, "")
	if m, _ = db.FieldMapping(ctx, site); len(m.Facets()) != 0 {
		t.Errorf("after reset: %v", m.Facets())
	}
}

func TestABadLabelIsRefusedAndChangesNothing(t *testing.T) {
	db, site := fieldsSet(t)
	ctx := context.Background()
	for _, bad := range []string{
		`author=fielded,Writers`,    // a label without the facet role
		`author=facet,"Writers`,     // an unterminated quote
		`author=facet,""`,           // an empty label
		`author=facet,Topics,Extra`, // two labels
		`author=Topics`,             // no role at all
		`author=facets`,             // a misspelt role is not a label
		`author=none,Topics`,        // none and a label
		`author=facet,` + strings.Repeat("x", 61),
		"author=facet,\"two\nlines\"",
		`author=facet,"a"b`,
	} {
		if err := db.AssignFields(ctx, site, []string{bad}); !errors.Is(err, ErrBadFieldMapping) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if m, _ := db.FieldMapping(ctx, site); len(m.Facets()) != 0 || strings.Join(m.Roles("author"), ",") != "fielded" {
		t.Errorf("a refused assignment changed the mapping: %v", m.Facets())
	}
}
