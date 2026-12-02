---
title: cmarkfind-list
section: 7
header: user manual
footer: version 0.0.2 4d63f75
date: 2026-11-28
author: R. S. Doiel
---

# NAME

cmarkfind-list — list the index sets, or show one

# SYNOPSIS

cmarkfind list [OPTIONS]

cmarkfind list [OPTIONS] INDEX-SET

# DESCRIPTION

Without an argument, list prints one line for each index set: its name, how it
was made (built, downloaded or referenced), its pages, and whether it is ignored,
then a last line for the index file: its path, size and schema version. With
INDEX-SET it shows that one: its name, source, pages, whether it is ignored, its
field mapping, the folder of its index, whether the index is built, its facets
and, when it is built, the index's generation, chunks and build time, the words
it holds without positions ("document-only"), the pages left out because they
are too big for an index file ("not indexed") and, for a downloaded or
referenced set, where it came from and when it was last checked. INDEX-SET is
named as for indexer fields (cmarkfind-indexer(7)).

# OPTIONS

-json
: Write the result as JSON (list: {"sets": [...], "file": {...}}; each set
  carries the facts above as keys).

# EXAMPLES

    cmarkfind list
    cmarkfind list rsdoiel.github.io
