---
title: cmarkfind-discover
section: 7
header: user manual
footer: version 0.0.2 4d63f75
date: 2026-11-28
author: R. S. Doiel
---

# NAME

cmarkfind-discover — find the index a site publishes

# SYNOPSIS

cmarkfind discover SITE

# DESCRIPTION

discover asks where a site publishes its index and says what it found, and
changes nothing: no corpus is opened or made and no index file is fetched, only
the manifest. SITE is a site address (https://example.org/) or the address of a
manifest.json. For a site, discover reads /.well-known/cmarkfind.json at the
site's root, a small JSON object such as {"index": "/cmarkfind/manifest.json"}
whose "index" is a path or address on the same site, ending in manifest.json
(at most 64 KiB; a key may not repeat; other keys are ignored). The file may
also hold a "search" key naming a search service's OpenSearch description; that
is for search clients, discover never follows it, and a file with "search" and
no "index" is a good file that names no manifest. When that file is not there,
or names no manifest, discover tries /cmarkfind/manifest.json. A site that names a
manifest that is missing is not searched at the default path instead. It
prints the manifest's address, how it was found, and the generation, page
count and build time the manifest declares.

# OPTIONS

-json
: Write the result as JSON.

# EXIT STATUS

1 when the site publishes no index (a site that offers only a search service is
one; or its cmarkfind.json names a manifest that is missing), 2 for a missing or
bad address, 65 when its cmarkfind.json or manifest is wrong (another origin, an
"index" that is empty or not a string, not a manifest.json, a repeated key, over
64 KiB, a format or analyzer this program does not know), and 69 when the site
cannot be reached. See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind discover https://example.org/
