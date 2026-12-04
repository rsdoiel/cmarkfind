---
title: cmarkfind-indexer-build
section: 7
header: user manual
footer: version 0.0.4 9e49484
date: 2026-12-04
author: R. S. Doiel
---

# NAME

cmarkfind-indexer-build — read a site's pages and build its index set

# SYNOPSIS

cmarkfind indexer build [OPTIONS] SOURCE

cmarkfind indexer build [OPTIONS] FOLDER SITE-URL

cmarkfind indexer build -name NAME [OPTIONS] FOLDER

cmarkfind indexer build -name NAME [OPTIONS] FILE.md

# DESCRIPTION

Build an index set from the pages a site's table of contents
(/.well-known/toc.opml) lists. SOURCE is a folder (a site on disk, nothing is
fetched) or an http:// or https:// address, either the site's address or its
toc.opml. The pages are read, the index set is made from them and nothing of the
pages is kept: only the index and the set's row in the index file
(cmarkfind-db(7)).

A build reads the whole site every time. Every listed page is asked for in full
(there is no If-None-Match), so a page the table of contents no longer lists is
not in the index set. A run that reads the same pages as the last build changes
nothing. A big site is one long run; the index set already there is kept if the
run fails, and so when a table of contents it includes cannot be read (one that
is answered 404 or 410 is gone, and so are its pages). When robots.txt allows none of the listed pages the build exits 1 and
says so, and an index set already there is removed.

A folder of Markdown files that is not a web site and has no outline (your notes,
a project's documents) is built with -name: every .md and .markdown file under
the folder is a page of the index set NAME, under
collection://NAME/path/to/file.md (the path is relative to the folder, with /
on every system, each part percent-encoded, so there is no drive letter and the
address does not change when the folder moves). Search it with search-set NAME,
or with the rest with search. Files and folders whose names start with a dot,
symbolic links and files over 8 MiB are not read. The folder is remembered:
indexer build -name NAME again, or indexer replace NAME, reads it again, and
another folder under the same name is refused until indexer delete NAME. A
relative link in a page resolves against its collection:// address.

When -name is given a file, it is a Markdown document of links, such as a list
of bookmarks, and the pages of the index set NAME are the pages it links to:
every http and https link in it (a bare address is one; an image is not), each
once, a #fragment left off. Only the linked page is read, its own links are not
followed, and it keeps its own address. A page that is not Markdown, or that
answers 406, is counted as skipped, one robots.txt keeps out as forbidden. The pause and robots.txt
apply to each host. An answer that would stop the build of a site drops only
the host that gave it: nothing more is asked of it, redirects to it included,
and the other hosts go on. The report names each link that failed and each host
dropped, and the exit status is that of the first failure. The set is what this
run read, so a page that fails is missing until a later build reads it; when no
page is read and some fail, the index set already there is kept. When
robots.txt allows none of the links (exit 1), or the document has none, the set
is removed. The document is at most 8 MiB. Its path is remembered while the set
exists: indexer replace NAME reads it again, and another file or folder under
the same name is refused until indexer delete NAME.

The web build is polite. It waits between requests to one host, names itself
in the User-Agent, and obeys robots.txt. The last two are settings kept in the
index file, not options: indexer robots off stops obeying robots.txt, and
indexer user-agent TEXT changes the name (cmarkfind-indexer(7)). A longer
Crawl-delay in robots.txt raises the wait; one over 30s refuses the build
(exit 1), and so does a robots.txt that forbids the table of contents or every
page it lists. cmarkfind discover SITE says beforehand what a build would meet
and about how long it takes.

A web build says how far it has come, on standard error only: the report on
standard output, -json and the exit status are the same. On a terminal one line
of at most 79 characters is redrawn: a bar, the pages dealt with out of those
listed, how many were read (and missing, failed, forbidden or skipped), after 5
page requests about how long is left, and the last answer and path. Elsewhere a
plain line is written when the number of pages is known, then at most one every
30s. The pages are in the index only when the build ends. While a Retry-After is
waited out, up to 2 minutes, the line does not change. A build from a document
of links is a web build in this and in what follows. A build of a folder
reports nothing.

# ARGUMENTS

SITE-URL
: Folders only. Index every page under this published address (scheme, host and
  path prefix) whatever the outline lists, keeping each page's own path. Needs
  an http or https address with no query or fragment; exit 2 otherwise, or with a
  web site.

# OPTIONS

-pause DURATION
: Wait between requests to one host. Default 1s, which is also the least; a
  longer Crawl-delay in robots.txt raises it. A site that answers 429 or 503,
  or fails 3 requests in a row, stops the build (exit 69); a held index set
  stays as it was. From a document of links, only that host is dropped.

-max-pages N
: List at most N pages from the table of contents (with -name, read at most N
  files of a folder, or N links of a document).

-name NAME
: Read FOLDER, or the pages FILE.md links to, as the index set NAME (1 to 40 of
  a-z, 0-9, - and _, starting with a letter or digit); a folder's outline is not
  read. Exit 2 with a SITE-URL or a web address.

-json
: Write the report as JSON.

# EXAMPLES

    cmarkfind indexer build ~/Sites/example.org https://example.org/
    cmarkfind indexer build https://rsdoiel.github.io
    cmarkfind indexer build -name bookmarks bookmarks.md

# EXIT STATUS

See cmarkfind-exit-status(7). A build in which some pages failed finishes, prints
its counts, and exits with the class of the first failure.

# SEE ALSO

cmarkfind(1), cmarkfind-indexer-delete(7), cmarkfind-db(7)
