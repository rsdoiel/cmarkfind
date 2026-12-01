---
title: cmarkfind-indexer-delete
section: 7
header: user manual
footer: version 0.0.2 4d63f75
date: 2026-11-28
author: R. S. Doiel
---

# NAME

cmarkfind-indexer-delete — delete an index set and its pages, or all of them

# SYNOPSIS

cmarkfind indexer delete [OPTIONS] INDEX-SET

cmarkfind indexer delete -all

# DESCRIPTION

Delete the pages stored from one site (a folder or an address, named as for
cmarkfind-indexer-build(7); a collection by its name), or every page. The site's set (cmarkfind-list(7)) and its
index go with its pages. 
# OPTIONS

-all
: Forget every page.

-dry-run
: Say how many pages would go; delete nothing.

-json
: Write {"forgotten": N, "dry_run": false}.

# EXIT STATUS

1 when SITE stored nothing. See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind indexer delete -dry-run https://example.org
    cmarkfind indexer delete ~/Sites/example.org

# SEE ALSO

cmarkfind(1), cmarkfind-indexer-build(7)
