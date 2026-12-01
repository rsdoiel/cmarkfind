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
was made (built, downloaded or referenced), its pages, and whether it is ignored. With
INDEX-SET it shows that one: its name, source, pages, whether it is ignored, its
field mapping, the folder of its index, whether the index is built and its
facets. INDEX-SET is named as for set (cmarkfind-set(7)).

# OPTIONS

-json
: Write the result as JSON (list: {"sets": [...]}).

# EXAMPLES

    cmarkfind list
    cmarkfind list rsdoiel.github.io
