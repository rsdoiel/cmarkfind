---
title: cmarkfind-indexer-delete
section: 7
header: user manual
footer: version 0.0.4 fceec98
date: 2026-12-03
author: R. S. Doiel
---

# NAME

cmarkfind-indexer-delete — delete an index set, or all of them

# SYNOPSIS

cmarkfind indexer delete [OPTIONS] INDEX-SET

cmarkfind indexer delete -all

# DESCRIPTION

Delete one index set: its row in the index file and its index folder. INDEX-SET
is named as for cmarkfind-indexer(7) (the name list shows, or a site's address; a
folder by its path). With -all, delete every index set. The pages themselves are
not touched: a site's files, or the pages of a downloaded set's publisher, are
not read or changed.

A first download of an index set that failed or was cancelled leaves its
verified files, so that the next one need not fetch them. delete INDEX-SET
removes them, named by the address that was downloaded, and says so. -all
removes every unfinished download too, those of no index set included, and says
how many. It leaves them in an index folder another index file owns.

# OPTIONS

-all
: Delete every index set.

-dry-run
: Say how many pages would go; delete nothing.

-json
: Write {"deleted": N, "dry_run": false}, with "unfinished": true when what was
  removed was an unfinished download. With -all, "unfinished_downloads": N counts
  the ones removed that belonged to no index set.

# EXIT STATUS

1 when INDEX-SET names nothing to delete. See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind indexer delete -dry-run https://example.org
    cmarkfind indexer delete ~/Sites/example.org

# SEE ALSO

cmarkfind(1), cmarkfind-indexer-build(7)
