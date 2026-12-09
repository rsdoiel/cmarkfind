---
title: cmarkfind-indexer
section: 7
header: user manual
footer: version 0.0.4 9e49484
date: 2026-12-04
author: R. S. Doiel
---

# NAME

cmarkfind-indexer — build, delete, download, reference, replace, refresh, check and set up index sets

# SYNOPSIS

cmarkfind indexer build [OPTIONS] SOURCE

cmarkfind indexer delete [OPTIONS] INDEX-SET

cmarkfind indexer download SITE

cmarkfind indexer reference SITE

cmarkfind indexer replace INDEX-SET

cmarkfind indexer refresh [SET]

cmarkfind indexer validate [SET]

cmarkfind indexer ignore SET

cmarkfind indexer unignore SET

cmarkfind indexer fields [-reset] SET [FIELD=ROLE[,ROLE]...]...

cmarkfind indexer robots [on|off|default]

cmarkfind indexer user-agent [TEXT|default]

# DESCRIPTION

An index is a folder of compressed files, made from the pages of one index set
(cmarkfind-list(7)), that a program can search without the pages (and, later,
over HTTP). Each set has an index folder of its own and there is no index of
all the sets. indexer build reads a site or folder and writes the index of that
one set (cmarkfind-indexer-build(7)); indexer replace makes a built set again
from the folder, web site or document of links it was built from, showing a web
build's progress as indexer build does. Building again replaces an index: the
generation number grows by one and files the new manifest no longer names are
removed once they are ten minutes old, so a search that began before the
rebuild can finish. The same pages always give the same files, so a set's
folder is a complete index that can be published as it is.

validate reads every file of an index and checks it against the digest in
manifest.json. list says what an index holds: pages, chunks, generation and
when it was built, and the words it holds without positions.

download and reference make an index set from the index a site publishes, so
that a site can be searched without reading its pages. download makes a
downloaded set: the index's files are fetched, checked against the digests in
its manifest and kept in the set's folder, and the set searches offline.
reference makes a referenced set: only the manifest is stored at first (checked
first). A search fetches the files it reads that are not kept yet, one request a
second or slower, checks each one against the manifest and keeps it, so a first
search can take many seconds, a repeated one asks for nothing, and a search that
needs a new file needs the site to be reachable. It always reads the stored
generation. Either way no page of the site is read: a hit shows the title and
snippet the index holds, and its tier is the set's source (mirror or
reference). The set is named as a build of the same site would name it, by the
address of its outline (https://example.org/.well-known/toc.opml), so a site
cannot be both built and downloaded: download or reference of a name that is
already a set exits 73. indexer replace makes either one again from its
manifest, and the set held stays until the new one is whole.
indexer delete removes a downloaded or referenced set with its folder, indexer
ignore leaves it out of search, and indexer fields is refused (its field mapping
is the publisher's).

refresh reads the manifest of a downloaded or referenced set again (of every
one, without SET) and acts by its generation. A higher generation replaces what
is held: a downloaded set fetches the files it does not hold, checks them all
and swaps them in whole, so the folder is always a complete index, and a
referenced set keeps the new manifest. An equal generation changes nothing and fetches no file. A
lower generation is refused as a rollback, exit 65, and nothing changes. A set
is as old as its last refresh: search never fetches a downloaded set and
nothing refreshes by itself. list shows each such set's manifest, the generation
held and when it was last checked.

Whatever asks a site for a published index (download, reference, replace,
refresh and a search of a referenced set) reads the site's robots.txt first and
makes one request at a time, a second or more apart, longer when Crawl-delay
asks. Disallow does not keep a published index from being read, but a
Crawl-delay over 30s refuses it (exit 1), indexer robots off or not. A 429 or 503 is
waited out once when its Retry-After is two minutes or less; otherwise it, a
robots.txt answer that is neither the file nor a sign there is none, or 3 other
failures in a row stop the run (exit 69) and the set held stays as it was. A
download that fails or is cancelled keeps the files that verified, and the next
one asks only for the rest. A big index takes a while: about a second for each
file.

A downloaded or referenced set that cannot be read when searching (the site is
down, or a file fails its digest) is left out of search with a warning on
standard error, and the others are searched. search-set of it fails with the
cause. A search in which every set failed exits with the class of the first
failure.

A word on a great many pages (a very common word such as "the", in any
language) can make its entry too big for one index file. Over about 2 MiB an
entry is written without positions: the index still knows which pages hold the
word and in which of title, description and body, and not where. A search for
the word, a prefix, a field clause and AND, OR and NOT work as before. A phrase
through such a word is checked against the text of each hit, so the answer is
exact; a query for a phrase through one reads the pages it shows, and the pages
above them that fail the check, and a limit keeps that small. The word is marked
in a snippet from the page's text. build prints these words with their page and
position counts, list prints the words, and a build that changes the set of
such words warns on standard error. A word of more than 128 bytes (a hash, a
pasted blob) is not indexed at all. A build that still cannot fit a file names
the word and exits 73; the index already in place is left as it was and keeps
answering searches.

A word that is on more than a million pages is more than a reader will take (a
posting list is one array, and a reader refuses one of over a million elements),
so the build stops, names the word and its page count, and exits 73 instead of
writing an index every search would call damaged; the index already in place is
kept.

A page whose own text is over one index file (about two million Chinese or
Japanese characters in a page) cannot be written. The build leaves that page out,
warns on standard error with its address, and goes on; the page is not
searchable. list INDEX-SET lists such pages as "not indexed".

The indexes are kept in the index directory, which index_dir in cmarkfind.yaml
names (by default a folder named index in the configuration directory), one
folder under sets/ in it for each set. indexer delete removes the set's index with the set.
An older cmarkfind kept one index for all the pages at the top of that folder;
the first build removes it.

The folder is the index file's own: the first index file to build into it writes
a small file, .cmarkfind-owner, naming itself, and a second index file pointed at
the same folder is refused (exit 78) instead of rebuilding over the first on every
search. A folder with no owner file goes to the first index file that builds in it.

# SETTINGS OF A WEB BUILD

robots shows whether a web build (cmarkfind-indexer-build(7)) obeys a site's
robots.txt, or with on, off or default sets it. user-agent shows the User-Agent
a web build sends, or with TEXT (1 to 200 printable characters) or default sets
it. Both are kept in the index file and read by every web build; the defaults
are robots on and cmarkfind/VERSION. Exit 2 for any other value.

# SETTINGS OF A SET

SET is the site as list shows it, or its address with or without the scheme,
the trailing slash and /.well-known/toc.opml, so rsdoiel.github.io names
http://rsdoiel.github.io/.well-known/toc.opml; a folder is named by its path.
A name that fits more than one set (the http and https of one host) is
refused and the candidates are listed.

ignore leaves a set out of search, so a near copy of a site you are not interested
in does not crowd a lookup with duplicates; search-set still reaches it. unignore
puts it back. Nothing is ignored until you say so. A set's ignored state is
shown by list.

fields shows how a set reads the front matter of its pages (the YAML header of
a Markdown file): one line for each field with its roles and, for a facet, its
label. title, description (with abstract as its alias) and body are built in.
FIELD=ROLE,ROLE sets a field's roles, FIELD=none (or FIELD=) turns a field off,
even a default one, and -reset returns the set to the default. Field names are
lower case in the mapping and in queries; a page's keys are matched without
regard to case. The roles:

    fielded   field:word finds pages by the words of the field (author:doiel)
    date      the field is a date: field:2026-06 and field:[2026-01 TO 2026-06}
    text      the field's words are searched with the description
    facet     a facet of the field: its values (a date's years) are counted in
              a result and followed as links

The default maps keywords and author as fielded and date, datepublished,
datecreated, datemodified, pubdate and created as date. Nothing is a facet until
the set says so: a blog that is always written by one person has no use for an
author facet, a newspaper has. A set defines its facets with one call; the last
item after the roles is the facet's label, quoted when it is more than one word
(single quotes round the argument in a shell), and with none the label is the
field's name as typed:

    cmarkfind indexer fields rsdoiel.github.io \
        'datePublished=date,facet,"Pub Date"' keywords=facet,fielded,Topics

    cmarkfind indexer fields my-novel dateCreated=date,facet dateModified=date,facet

A date field with the facet role is a facet of years, so a writing tool can
facet on the date a piece was created and the date it was last changed
independently. There is no date a page is "dated" by: each date field is queried
under its own name. A set's new mapping is used by its next build. A date that cannot be read (not YYYY, YYYY-MM,
YYYY-MM-DD, or a day with a time) is warned about, once for the page and field,
and the page is left without it. list SET shows a set's facets.

# OPTIONS

-reset
: With fields, return the set's field mapping to the default.

-json
: Write the result as JSON.

# EXIT STATUS

66 when SET is not a set or has no index (or there is no index file), 2 when SET
fits more than one set, 65 when an index is damaged, 73 when an index cannot be
written. validate checks every set and exits with the first failure's class.
download, reference, refresh and replace exit 1 when the site's robots.txt
Crawl-delay is over 30s. download and reference exit 2 for a missing or bad
address, 66 when the site publishes no index, 65 when the index fails
verification or needs a feature or analyzer this program lacks, 69 when the
site cannot be reached, and 73 when the name is already a set; a failure
leaves no set and no files behind. refresh tries every set and exits with the
class of the first failure (65 for a rollback or a file that fails
verification, 69 when a site cannot be reached), saying which set failed on
standard error; a SET that is built here is exit 2, and one that does not
exist is 66. See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind indexer build https://rsdoiel.github.io
    cmarkfind indexer validate
    cmarkfind indexer download https://example.org/
    cmarkfind indexer reference https://example.org/
    cmarkfind indexer refresh

# SEE ALSO

cmarkfind(1), cmarkfind-search(7), cmarkfind-query(7), cmarkfind-db(7)
