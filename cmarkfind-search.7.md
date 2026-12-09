---
title: cmarkfind-search
section: 7
header: user manual
footer: version 0.0.5 e324b23
date: 2026-12-09
author: R. S. Doiel
---

# NAME

cmarkfind-search — search the index sets

# SYNOPSIS

cmarkfind search [OPTIONS] QUERY...

# DESCRIPTION

Search the index sets and print the hits as a Markdown list: each is a link
(title as the text, address as the target, with #heading added when the match is
under a heading below the page's title), then a line with its tier, then
the matching text with the matched words in
**bold**. The output can be saved as a .md file or read in cmarkbrowser. -json
has the same facts for programs. The count and how many pages were searched go to standard error.
QUERY is words, "phrases", AND, OR, NOT, -word, word* and title:word; see
cmarkfind-query(7). Text that is not valid query syntax is searched as plain
words. The search reads the index of every set that is not ignored
(cmarkfind-list(7)), each set alone, and merges the answers by reciprocal rank
fusion, so a small site's best page is not buried by a large site's several
matches. A set's index is made by indexer build (cmarkfind-indexer(7)); a set
whose index is missing is left out and a warning says so. To search one set only,
see cmarkfind-search-set(7).

A set can define facets (cmarkfind-list(7)). When the sets searched define some and
the result has values for them, the Markdown has two lists: Facets first, each
facet under its label with its values as links labelled with the value and its
count, then Results, the hits as before. A facet link runs the query again
restricted to that value: its target is ?q= and the new query encoded (and &set=
and the set for search-set), for example (QUERY) AND keywords:"go" or
(QUERY) AND datepublished:[2026 TO 2026]. The counts are of the whole result,
not the page shown. With no facets the output is the one list of hits. -json has
the same in "facets": an object by field, each with its "label" and its "values",
each value with its "count" and its "query".

# OPTIONS

-limit N
: At most N hits. Default 10.

-json
: Write {"hits": [...], "searched": N}; each hit has "anchor", the heading slug
  (empty when there is none).

Use -- before a query that starts with a dash.

# EXIT STATUS

1 when nothing matches, or every set is ignored; 66 when there is no index file yet.
See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind search oberon compiler
    cmarkfind search -json '"shallow water"' | jq .

# SEE ALSO

cmarkfind(1), cmarkfind-query(7), cmarkfind-db(7)
