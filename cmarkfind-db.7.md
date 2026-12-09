---
title: cmarkfind-db
section: 7
header: user manual
footer: version 0.0.4 9e49484
date: 2026-12-04
author: R. S. Doiel
---

# NAME

cmarkfind-db — the index file cmarkfind keeps

# DESCRIPTION

The index file is one SQLite3 file. It holds no page: for each index set it holds
the name, where it came from, its field mapping, whether it is ignored and the
state of its last build. The index of each set (cmarkfind-list(7)) is made when
the set is built and kept in a folder beside the file (cmarkfind-indexer(7));
that index holds the text that searches and snippets use. Nothing leaves the
machine when you search.

The file is named, in this order, by -db FILE, by -dir DIR (DIR/corpus.db), by
the CMARKFIND_DB variable, by the CMARKFIND_DIR variable (a folder, as -dir), by a
folder named .cmarkfind in the working directory (that one only, never a
parent's, and only when it exists: a research workspace keeps its own), or it is
cmarkfind/corpus.db in your user data directory. A service names one folder with
CMARKFIND_DIR; server show says which was used and why. indexer build creates it
(and its folder);
search and list need it to exist. Several programs may open it at once (WAL
mode), and cmarkbrowser searches and builds with the same file.

The tier says how a page came in: own (a site on disk), toc (a table of contents
read over the web), read (a page you read in cmarkbrowser) or bookmarked. It
breaks ties between hits that rank the same.

The file carries a schema version. A file from an older cmarkfind is upgraded in
place (schema 9 drops the table of pages and the tables that existed for it); a
file from a newer one is refused (exit 65), and the file is not changed.

Page text comes from sites you do not control. Search results show it as text
only: no link, image, HTML or terminal hyperlink in it is made live.

# SEE ALSO

cmarkfind-indexer-build(7), cmarkfind-search(7), cmarkfind-list(7), cmarkfind-indexer-delete(7)
