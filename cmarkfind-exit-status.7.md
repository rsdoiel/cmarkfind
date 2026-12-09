---
title: cmarkfind-exit-status
section: 7
header: user manual
footer: version 0.0.4 9e49484
date: 2026-12-04
author: R. S. Doiel
---

# NAME

cmarkfind-exit-status — what the exit codes mean

# DESCRIPTION

cmarkfind uses the exit codes of the workspace convention. With -json a failure
is also written to standard output as {"error": "...", "class": "...", "code": N}.

# EXIT STATUS

0
: Success.

1
: The answer is no: search or search-set found nothing, or every set is ignored; indexer delete's INDEX-SET
  had nothing to act on; robots.txt forbids the table of contents, or every page
  it lists; a Crawl-delay over 30s refuses a build or a published index;
  completion uninstall found nothing, or completion check found a
  problem; discover found nothing to build from, or robots.txt allows no way to.

2
: Bad command line: unknown verb, option or topic, missing argument, bad value;
  a query is too large (over 1,024 bytes, 64 clauses or 8 levels of parentheses);
  a set name that fits more than one set (the http and https of one host).

65
: The file is not an index file or has a newer schema; a source is malformed; an
  index is damaged (a file does not match its digest, or the manifest is wrong);
  a site's cmarkfind.json is wrong; an index to download or reference fails verification;
  a published index has a lower generation than the one held (a rollback).

66
: A folder, the index file (for search and list), a table of contents or
  cmarkfind.yaml (in a directory that must have it) is missing;
  a set is not known; an index is missing (no manifest.json in its folder), or
  a site publishes none (indexer download and reference).

69
: The site cannot be reached, or its answers stopped the run
  (cmarkfind-indexer(7)).

70
: A bug.

73
: The index file or its directory, or an index's directory, cannot be created;
  completion's script or its directory cannot be created, or a file cmarkfind did
  not write is in the way; indexer download or reference of a name that is already a set; server on a port that is in use.

74
: A read or write failed part way: completion's startup file.

75
: The index file is locked by another program; try again.

77
: The system refused access, or the port server was asked for.

78
: cmarkfind.yaml cannot be used (not YAML, an unknown key, a refused value), or
  the index directory belongs to another index file. Give each index file its own
  with index_dir.

# SEE ALSO

cmarkfind(1), cmarkfind-db(7)
