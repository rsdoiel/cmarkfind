package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/rsdoiel/cmarkfind"
)

/** Topic is one subject of `cmarkfind help`: a manual page of section 7,
 * cmarkfind-NAME(7).
 *
 * Fields:
 *   Name (string)    — the topic and the last part of the page's name
 *   Summary (string) — one line, shown by `help index` and as the page's NAME
 *   Body (string)    — the page after NAME, in Markdown, with # headings
 *
 * Example:
 *   for _, t := range cli.Topics { fmt.Println(t.Name, t.Summary) }
 */
type Topic struct {
	Name, Summary, Body string
}

/** Topics lists the help topics in the order `help index` shows them: the
 * verbs, then the subjects that belong to no one verb. The Makefile's TOPICS
 * line names the same set (a test checks it).
 *
 * Example:
 *   n := len(cli.Topics)
 */
var Topics = []Topic{
	{"fill", "read a site's pages into the corpus", `# SYNOPSIS

cmarkfind fill [OPTIONS] SOURCE

cmarkfind fill -name NAME [OPTIONS] FOLDER

# DESCRIPTION

Read the pages a site's table of contents (/.well-known/toc.opml) lists and
store them. SOURCE is a folder (a site on disk, nothing is fetched) or an
http:// or https:// address, either the site's address or its toc.opml.

Pages already stored are asked for again only if they changed: the web fill
sends If-None-Match and takes a 304 as unchanged. A page the table of contents
no longer lists is marked gone and is not searched. A page that is excluded (see
cmarkfind-exclude(7)) is neither stored nor requested.

A folder of Markdown files that is not a web site and has no outline (your notes,
a project's documents) is read with -name: every .md and .markdown file under
the folder becomes a page of the collection NAME, stored under
collection://NAME/path/to/file.md (the path is relative to the folder, with /
on every system, each part percent-encoded, so there is no drive letter and the
address does not change when the folder moves). A collection is an index set like
any other (cmarkfind-set(7)): search it with search-set NAME, or with the rest
with search. Files and folders whose names start with a dot, symbolic links and
files over 8 MiB are not read. The folder is remembered: fill -name NAME again
rereads it, and another folder under the same name is refused until forget NAME.
A relative link in a page resolves against its collection:// address.

The web fill is polite. It waits between requests to one host, names itself in
the User-Agent, and obeys robots.txt.

A big site can be read a few pages at a time. With -batch N a fill asks about at
most N pages, never-asked pages first, then the ones checked longest ago, and
says how many remain. Run it again to continue; with -every it does so by
itself.

# OPTIONS

-pause DURATION
: Wait between requests to one host. Default 1s.

-robots
: Obey robots.txt. Default true; -robots=false ignores it.

-user-agent TEXT
: The User-Agent sent. Default cmarkfind/VERSION.

-max-pages N
: List at most N pages from the table of contents (with -name, read at most N files).

-depth N
: Follow included outlines N levels.

-site-url ADDRESS
: Folders only. Store every page under this published address (scheme, host and
  path prefix) whatever the outline lists, keeping each page's own path. Needs
  an http or https address with no query or fragment; exit 2 otherwise, or with a
  web site. Filling again with another address marks the old ones gone.

-name NAME
: Read FOLDER as the collection NAME (1 to 40 of a-z, 0-9, - and _, starting
  with a letter or digit), whatever outline it holds. Exit 2 with -site-url,
  -depth, -batch or a web address.

-batch N
: Ask about at most N pages, then stop (web sites only).

-every DURATION
: With -batch, run another batch every DURATION until interrupted.

-until-done
: With -every, stop when no listed page is unasked.

-json
: Write the report as JSON.

# EXAMPLES

    cmarkfind fill ~/Sites/example.org
    cmarkfind fill https://rsdoiel.github.io
    cmarkfind fill -batch 25 -every 1h -until-done https://example.org

# EXIT STATUS

See cmarkfind-exit-status(7). A fill in which some pages failed finishes, prints
its counts, and exits with the class of the first failure.

# SEE ALSO

cmarkfind(1), cmarkfind-exclude(7), cmarkfind-forget(7), cmarkfind-corpus(7)
`},
	{"search", "search the corpus", `# SYNOPSIS

cmarkfind search [OPTIONS] QUERY...

# DESCRIPTION

Search the corpus and print the hits as a Markdown list: each is a link
(title as the text, address as the target, with #heading added when the match is
under a heading below the page's title), then a line with its tier, whether
it is pinned and its tags, then the matching text with the matched words in
**bold**. The output can be saved as a .md file or read in cmarkbrowser. -json
has the same facts for programs. The count and how many pages were searched go to standard error.
QUERY is words, "phrases", AND, OR, NOT, -word, word* and title:word; see
cmarkfind-query(7). Text that is not valid query syntax is searched as plain
words. The search reads the index of every set that is not ignored
(cmarkfind-set(7)), each set alone, and merges the answers by reciprocal rank
fusion, so a small site's best page is not buried by a large site's several
matches. A set's index is built after the fill that changed it
(cmarkfind-indexer(7)); one that is missing is built first, which takes a few
seconds on a large set. To search one set only, see cmarkfind-search-set(7).

A set can define facets (cmarkfind-set(7)). When the sets searched define some and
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

1 when nothing matches, or every set is ignored; 66 when there is no corpus yet.
See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind search oberon compiler
    cmarkfind search -json '"shallow water"' | jq .

# SEE ALSO

cmarkfind(1), cmarkfind-query(7), cmarkfind-corpus(7)
`},
	{"indexer", "build, check and list a search index, and find a site's published one", `# SYNOPSIS

cmarkfind indexer build [-chunk N] [SET]

cmarkfind indexer validate [SET]

cmarkfind indexer [list] [SET]

cmarkfind indexer discover SITE

cmarkfind indexer add [-reference] SITE

cmarkfind indexer refresh [SET]

# DESCRIPTION

An index is a folder of compressed files, made from the pages of one set
(cmarkfind-set(7)), that a program can search without the corpus (and, later,
over HTTP). Each set has an index folder of its own and there is no index of
the whole corpus. build writes the index of every set that needs one, or of
SET: a set needs one when it has none, when the one there is not the one this
corpus last built, or when what it is made from has changed (its pages after
exclusions, its field mapping). A set that needs nothing is left alone, and
build says how many it built and how many it left. Building again replaces an
index: the generation number grows by one and files the new manifest no longer
names are removed once they are ten minutes old, so a search that began before
the rebuild can finish. The same pages always give the same files, so a set's
folder is a complete index that can be published as it is.

validate reads every file of an index and checks it against the digest in
manifest.json. list says what an index holds: pages, chunks, generation and
when it was built, and the words it holds without positions.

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

add makes a set from the index a site publishes, so that a site can be searched
without reading its pages. By default the set is a mirror: the index's files
are fetched, checked against the digests in its manifest and kept in the set's
folder, and the set searches offline. With -reference it is a reference: only
the manifest is kept (checked first), and every search fetches the files it
reads, checking each one against the manifest, so it needs the site to be
reachable and always reads the stored generation. Either way no page of the
site is in the corpus: a hit shows the title and snippet the index holds, its
tier is the set's source (mirror or reference), and pins, tags and exclusions
apply to it by address as to any hit. An exclusion drops the hit at search
time and leaves the published index as it is. The set is named as a fill of the
same site would name it, by the address of its outline
(https://example.org/.well-known/toc.opml), or by the manifest's address when
add is given one, so a site cannot be both filled and mirrored: add of a name
that is already a set exits 73, and fill of a mirror or reference exits 1. forget
removes a mirror or reference with its folder, set ignore leaves it out of
search, and set fields is refused (its field mapping is the publisher's).

refresh reads the manifest of a mirror or reference again (of every one, without
SET) and acts by its generation. A higher generation replaces what is held: a
mirror fetches every file again, checks them and swaps them in whole, so the
folder is always a complete index, and a reference stores the new manifest. An
equal generation changes nothing and fetches no file. A lower generation is
refused as a rollback, exit 65, and nothing changes. A set is as old as its last
refresh: search never fetches a mirror and nothing refreshes by itself. list
shows each mirror's and reference's manifest, the generation held and when it
was last checked.

A mirror or reference that cannot be read when searching (the site is down, or a
file fails its digest) is left out of search with a warning on standard error,
and the others are searched. search-set of it fails with the cause. A search in
which every set failed exits with the class of the first failure.

A word on a great many pages (a very common word such as "the", in any
language) can make its entry too big for one index file. Over about 2 MiB an
entry is written without positions: the index still knows which pages hold the
word and in which of title, description and body, and not where. A search for
the word, a prefix, a field clause and AND, OR and NOT work as before. A phrase
through such a word is checked against the text of each hit, so the answer is
exact; a query for a phrase through one reads the pages it shows, and the pages
above them that fail the check, and a limit keeps that small. The word is marked
in a snippet from the page's text. build
prints these words with their page and position counts, list prints the words, and a
fill, forget or exclude that rebuilds warns on standard error when the set of
words has changed. A word of more than 128 bytes (a hash, a pasted blob) is not
indexed at all. A build that still cannot fit a file names the word and exits
73; the index already in place is left as it was and keeps answering searches.

A word that is on more than a million pages is more than a reader will take (a
posting list is one array, and a reader refuses one of over a million elements),
so the build stops, names the word and its page count, and exits 73 instead of
writing an index every search would call damaged; the index already in place is
kept. A corpus of that size is far beyond what a rebuild after every fill suits.

A page whose own text is over one index file (about two million Chinese or
Japanese characters in a page) cannot be written. The build leaves that page out,
warns on standard error with its address, and goes on; the page stays in the
corpus and is not searchable. stats lists such pages as "not indexed".

The indexes are kept in the folder named by the CMARKFIND_INDEX variable, else
a folder named index beside the corpus file (so -db moves both), one folder
under it for each set. A fill, forget or exclude that changed pages builds the
indexes of the sets it touched, and plain search reads them; a search that finds
one missing, or built by something else, builds it first. forget removes the
set's index with its pages. An older cmarkfind kept one index for the whole
corpus at the top of that folder; the first build removes it.

The folder is the corpus's own: the first corpus to build into it writes a small
file, .cmarkfind-owner, naming itself, and a second corpus pointed at the same
folder is refused (exit 78) instead of rebuilding over the first on every
search. A folder with no owner file goes to the first corpus that builds in it.

# OPTIONS

-chunk N
: Entries per word file when building. Default 10000.

-reference
: With add: keep only the manifest and fetch the files at each search.

-json
: Write the result as JSON.

# EXIT STATUS

66 when SET is not a set or has no index (or there is no corpus), 2 when SET
fits more than one set, 65 when an index is damaged, 73 when an index cannot be
written. validate checks every set and exits with the first failure's class.
discover exits 1 when the site publishes no index (a site that offers only a
search service is one; or its cmarkfind.json names a manifest that is missing), 2 for a missing or bad address, 65 when its
cmarkfind.json or manifest is wrong (another origin, an "index" that is empty
or not a string, not a manifest.json, a repeated key, over 64 KiB, a format or analyzer this program does not know),
and 69 when the site cannot be reached. add exits 2 for a missing or bad
address, 66 when the site publishes no index, 65 when the index fails
verification or needs a feature or analyzer this program lacks, 69 when the site
cannot be reached, and 73 when the name is already a set; a failure leaves no
set and no files behind. refresh tries every set and exits with the class of the
first failure (65 for a rollback or a file that fails verification, 69 when a
site cannot be reached), saying which set failed on standard error; a SET that is
built here is exit 2, and one that does not exist is 66. See
cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind indexer build
    cmarkfind indexer build rsdoiel.github.io
    cmarkfind indexer validate
    cmarkfind indexer discover https://example.org/
    cmarkfind indexer add https://example.org/
    cmarkfind indexer add -reference https://example.org/
    cmarkfind indexer refresh

# SEE ALSO

cmarkfind(1), cmarkfind-set(7), cmarkfind-search(7), cmarkfind-query(7), cmarkfind-corpus(7)
`},
	{"server", "run a search service for this machine only", `# SYNOPSIS

cmarkfind server [-json]

cmarkfind server port [-json] N

cmarkfind server set NAME VALUE

cmarkfind server show [-json]

# DESCRIPTION

server answers searches over the web, on this machine and no other, so a
browser, cmarkbrowser or a script can search the corpus. It listens on
127.0.0.1 only, answers only requests made for localhost or 127.0.0.1 with the
port it listens on, sends no CORS header, answers GET and HEAD only, and never
changes the corpus or builds an index. No login, no TLS: anyone who can use this
machine can search it. It prints listening on and its address as its first line
(with -json, {"url": ..., "port": ...}) and stops cleanly on Ctrl-C or SIGTERM.
A set whose index is missing is left out of searches, and server says how many
on standard error when it starts; run cmarkfind indexer build.

The addresses: / is a small search page; /search is the search; /opensearch.xml
describes the search for a browser, which can build a search box from it. The
description is OpenSearch 1.1: one Url for each of Markdown, HTML and JSON, whose
templates take {searchTerms} and the optional {count?} and {startIndex?}, so a
client uses the one for the format it reads. A browser finds it from the link in
the head of every HTML page. A client that reads Markdown or JSON has no head to
look in, so every response, errors included, also carries the header

    Link: </opensearch.xml>; rel="search"; type="application/opensearchdescription+xml"; title="cmarkfind"

with a relative target, which names the description at the address the client
already used. A program that asks for Markdown can read the header from any
answer (a HEAD request will do), fetch the description, and build a search from
the Markdown Url in it. The
search, and the pages below, come in three formats: Markdown (the default), HTML
(a .html suffix, or Accept: text/html) and JSON (.json, or Accept:
application/json). A suffix picks the format unless the client's Accept does not
accept it at all: a client that asks only for text/markdown, as BonBon does,
gets Markdown at /search.html, and a browser, whose Accept includes */*, gets
the HTML. The page /search.html has a form and a link a browser reads to find
the description.

/search takes q (the query, as cmarkfind-query(7) describes, at most 1,024
bytes), set (one set, by a name set list shows, else every set not ignored),
count (hits on a page, 1 to the results setting, which is the default too) and
startIndex (the first hit, counted from 1). A parameter that is not allowed is
400 and names itself. Every format says how many hits matched in all
(totalResults in JSON), where the page starts (startIndex) and how many it holds
(itemsPerPage), and links the page before and after (previous and next in JSON,
relative links such as ?q=oberon&startIndex=101&count=100). Markdown and HTML
say Hits 101 to 200 of 250. A facet is a link like any other: relative, so it
runs the narrowed search in the same format, at its first page.

Unless the info setting is off, /version says the program's name, version,
release date and hash; /stats says the settings (and which are stored), how long
the server has run, how many requests it answered by class, how many searches
ran and were turned away because it was busy, and how many sets and pages the
corpus has; and /sets lists the sets by the name set takes, with their source,
pages and whether they are ignored or built. A set's name is its site key, which
for a folder you filled is the folder's path: turn info off if other users of
this machine should not see it.

Searches are limited: concurrency of them at once (a further one is 503 with
Retry-After), a request line of 8 KiB, headers of 16 KiB, and time to send a
request. The HTML pages have no style of their own, so the browser's applies;
the css setting adds one stylesheet link.

server port N runs the service once on port N (0 takes a free port) and stores
nothing. server set NAME VALUE stores a setting in the corpus, to take effect
the next time the server starts, and default as VALUE removes it. server show
lists them. The settings are:

port
: The port, 0 to 65535, default 8900. A stored 0 takes a free port each time.

concurrency
: Searches at once, 1 to 256, default the number of CPUs (at least 2).

results
: The most hits on a page, 1 to 1000, default 100.

css
: A stylesheet to link from the HTML pages: an http or https address, or a path
  starting with a slash. The page's content security policy allows that one
  place for styles and nothing more. Default none.

info
: on or off: whether /version, /stats and /sets answer. Default on.

title
: The service's name, 1 to 16 characters of plain printable ASCII (no quote,
  apostrophe, backslash, angle bracket or ampersand, and no space at either end).
  Default cmarkfind. It is the name a browser offers in "Add NAME" for the search
  box, and it is in the description, the title of the Link header and of the
  HTML discovery link, and the heading of the search page. Give each cmarkfind
  on a network a title of its own, a host or a project, so that the names differ.

# OPTIONS

-json
: Write the result as JSON (for the first line, show and set).

# EXIT STATUS

2 for a bad sub-verb, setting name or value, or port; 66 when there is no
corpus; 73 when the port is in use or the listener cannot be made; 77 when the
system refuses the port (those below 1,024, for an ordinary user); 74 when a
setting cannot be written. A failed request is an HTTP status, never the exit
status. See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind server show
    cmarkfind server set results 50
    cmarkfind server set css https://example.org/site.css
    cmarkfind server set info off
    cmarkfind server set title wren-notes
    cmarkfind server
    cmarkfind server port 0

# SEE ALSO

cmarkfind(1), cmarkfind-search(7), cmarkfind-query(7), cmarkfind-set(7), cmarkfind-indexer(7), cmarkfind-exit-status(7)
`},
	{"set", "list and manage index sets", `# SYNOPSIS

cmarkfind set list

cmarkfind set show SET

cmarkfind set ignore SET

cmarkfind set unignore SET

cmarkfind set fields [-reset] SET [FIELD=ROLE[,ROLE]...]...

# DESCRIPTION

An index set is one instance of a site: a table of contents on the web, or a
folder on this machine. The same site can be several sets (a copy you are
editing, the one on the local network, the public mirror), each searched on its
own. fill makes a set for each site it reads, and forget removes it with its
index. Each set has an index of its own (cmarkfind-indexer(7)).

search reads every set that is not ignored and merges them
(cmarkfind-search(7)); search-set reads one (cmarkfind-search-set(7)).

SET is the site as stats shows it, or its address with or without the scheme,
the trailing slash and /.well-known/toc.opml, so rsdoiel.github.io names
http://rsdoiel.github.io/.well-known/toc.opml; a folder is named by its path.
A name that fits more than one set (the http and https of one host) is
refused and the candidates are listed.

list names every set with its source, its pages and whether it is ignored.
show says what one holds, where its index is, its field mapping and, for a
collection (cmarkfind-fill(7)), the folder it reads. ignore
leaves a set out of search, so a near copy of a site you are not interested in
does not fill a lookup with duplicates; search-set still reaches it. unignore
puts it back. Nothing is ignored until you say so.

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

    cmarkfind set fields rsdoiel.github.io \
        'datePublished=date,facet,"Pub Date"' keywords=facet,fielded,Topics

    cmarkfind set fields my-novel dateCreated=date,facet dateModified=date,facet

A date field with the facet role is a facet of years, so a writing tool can
facet on the date a piece was created and the date it was last changed
independently. There is no date a page is "dated" by: each date field is queried
under its own name. Changing a set's mapping builds its index again at once. A
page's front matter is kept when it is filled, so a page stored before this was
read again on the next fill. A date that cannot be read (not YYYY, YYYY-MM,
YYYY-MM-DD, or a day with a time) is warned about, once for the page and field,
and the page is left without it. show lists a set's facets.

Pins, tags and exclusions belong to the corpus and apply in every set.

# OPTIONS

-reset
: With fields, return the set's field mapping to the default.

-json
: Write the result as JSON (list: {"sets": [...]}).

# EXIT STATUS

66 when SET is not a set, 2 when it fits more than one, an argument is missing, or
a role, a field name or an assignment is not usable (a built-in field cannot be
mapped).
list of a corpus with no sets is 0 and prints nothing. See
cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind set list
    cmarkfind set ignore tortuga.local
    cmarkfind set show rsdoiel.github.io

# SEE ALSO

cmarkfind(1), cmarkfind-search(7), cmarkfind-search-set(7), cmarkfind-indexer(7)
`},
	{"search-set", "search one set", `# SYNOPSIS

cmarkfind search-set [OPTIONS] SET QUERY...

# DESCRIPTION

Search one index set (cmarkfind-set(7)) and print the hits as search does
(cmarkfind-search(7)). The set is searched whether or not it is ignored, and
nothing from any other set is shown. SET is named as for set show.

# OPTIONS

-limit N
: At most N hits. Default 10.

-tag TAG
: Only pages with the tag; repeat for several.

-pinned
: Only pinned pages.

-json
: As search.

# EXIT STATUS

1 when nothing matches, 66 when SET is not a set, 2 when it fits more than one.
See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind search-set rsdoiel.github.io "OBNC AND Oberon Compiler"

# SEE ALSO

cmarkfind(1), cmarkfind-search(7), cmarkfind-set(7), cmarkfind-query(7)
`},
	{"stats", "say what the corpus holds", `# SYNOPSIS

cmarkfind stats [OPTIONS]

# DESCRIPTION

Say what the corpus holds: pages, pages gone, counts by site and tier, how many
listed pages have not been fetched yet, the file's size and its schema version,
and, when there are any, the very common words the index holds without
positions (see cmarkfind-indexer(7)); JSON has them as "document_only". A page
whose text is too big for one index file (about two million Chinese or Japanese
characters) is stored but left out of the index: a "not indexed" line names it
(JSON: "not_indexed", a list, empty when nothing is missing) until the page is
excluded, forgotten or replaced by a smaller one.

# OPTIONS

-json
: Write the result as JSON.

# EXIT STATUS

66 when there is no corpus yet. See cmarkfind-exit-status(7).

# SEE ALSO

cmarkfind(1), cmarkfind-corpus(7)
`},
	{"forget", "delete a site's pages, or every page", `# SYNOPSIS

cmarkfind forget [OPTIONS] SITE

cmarkfind forget -all

# DESCRIPTION

Delete the pages stored from one site (a folder or an address, named as for
cmarkfind-fill(7); a collection by its name), or every page. The site's set (cmarkfind-set(7)) and its
index go with its pages. Exclusions are kept, so a later fill does not bring back
what exclude keeps out.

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

    cmarkfind forget -dry-run https://example.org
    cmarkfind forget ~/Sites/example.org

# SEE ALSO

cmarkfind(1), cmarkfind-exclude(7), cmarkfind-fill(7)
`},
	{"exclude", "keep an address prefix out of the corpus", `# SYNOPSIS

cmarkfind exclude [OPTIONS] PREFIX

cmarkfind exclude -list

# DESCRIPTION

Keep every page whose address starts with PREFIX out of the corpus. Stored pages
under it are deleted; later fills skip them and do not request them.

PREFIX is an http:// or https:// address, matched as plain text, so end a folder
with a slash: https://example.org/drafts/ (without the slash,
https://example.org/drafts-old matches too).

# OPTIONS

-list
: Show the rules.

-json
: Write the result as JSON.

# EXAMPLES

    cmarkfind exclude https://example.org/drafts/
    cmarkfind exclude -list

# SEE ALSO

cmarkfind(1), cmarkfind-unexclude(7), cmarkfind-forget(7), cmarkfind-fill(7)
`},
	{"unexclude", "remove an exclusion", `# SYNOPSIS

cmarkfind unexclude PREFIX

# DESCRIPTION

Remove an exclusion. The pages it kept out come back with the next fill.

# OPTIONS

-json
: Write {"prefix": ..., "removed": true|false}.

# EXIT STATUS

1 when there was no such rule. See cmarkfind-exit-status(7).

# SEE ALSO

cmarkfind(1), cmarkfind-exclude(7)
`},
	{"pin", "keep a page near the top of the results", `# SYNOPSIS

cmarkfind pin ADDRESS...

cmarkfind pin -list

# DESCRIPTION

Pin pages. A pinned page that matches a search is listed before the other
matches; among the pinned ones, and among the others, the order is as before.
A pin never makes a page match, and a page marked gone is not searched.

ADDRESS is the page's published address as search shows it, an http:// or
https:// address, matched as written. Pinning twice does nothing. An address the
corpus does not hold may be pinned (the page may be filled later); that is
noted on standard error. Pins are kept by forget and by a refill.

# OPTIONS

-list
: Show the pinned addresses with their titles, and whether each page is stored,
  gone or not in the corpus.

-json
: Write the result as JSON.

# EXAMPLES

    cmarkfind pin https://example.org/oberon.md
    cmarkfind pin -list
    cmarkfind search -pinned compiler

# SEE ALSO

cmarkfind(1), cmarkfind-unpin(7), cmarkfind-search(7), cmarkfind-tag(7)
`},
	{"unpin", "remove a pin", `# SYNOPSIS

cmarkfind unpin ADDRESS...

# DESCRIPTION

Remove pins. The pages stay in the corpus.

# OPTIONS

-json
: Write {"unpinned": N}.

# EXIT STATUS

1 when none of the addresses was pinned. See cmarkfind-exit-status(7).

# SEE ALSO

cmarkfind(1), cmarkfind-pin(7)
`},
	{"tag", "give a page your own tags", `# SYNOPSIS

cmarkfind tag ADDRESS TAG...

cmarkfind tag -list [ADDRESS]

# DESCRIPTION

Give a page tags, your own words for what it is about. A tag is 1 to 64 letters,
digits, - or _ and is folded to lower case. Tags are not part of the page text:
a plain word does not match a tag. Find pages by tag with
cmarkfind search -tag TAG; give -tag more than once and a page must carry every
tag. Tags are kept by forget and by a refill. Front matter tags are not read.

# OPTIONS

-list
: Show every tag with the number of pages that carry it, or with an ADDRESS,
  that page's tags.

-json
: Write the result as JSON.

# EXAMPLES

    cmarkfind tag https://example.org/oberon.md compilers history
    cmarkfind search -tag compilers
    cmarkfind search -tag compilers -tag history oberon

# SEE ALSO

cmarkfind(1), cmarkfind-untag(7), cmarkfind-search(7), cmarkfind-pin(7)
`},
	{"untag", "take tags off a page", `# SYNOPSIS

cmarkfind untag ADDRESS TAG...

# DESCRIPTION

Take tags off a page.

# OPTIONS

-json
: Write {"address": ..., "removed": N}.

# EXIT STATUS

1 when the page carried none of the tags. See cmarkfind-exit-status(7).

# SEE ALSO

cmarkfind(1), cmarkfind-tag(7)
`},
	{"verbs", "list the verbs and their options", `# SYNOPSIS

cmarkfind verbs [-json]

# DESCRIPTION

List every verb with a one-line summary. With -json the output is
{"verbs": [{"name", "summary", "subverbs", "flags"}]}: the flags of each verb,
each with its name and whether it is a switch ("bool": true) or takes a value.
A verb with subverbs (indexer) lists the flags of each under "sub". The lists
are read from the verbs themselves, the ones shell completion uses. It opens no
corpus.

# OPTIONS

-json
: Write the list as JSON.

# EXIT STATUS

0
: Success.

2
: An argument or an unknown option.

See cmarkfind-exit-status(7).

# SEE ALSO

cmarkfind(1), cmarkfind-completion(7)
`},
	{"completion", "set up tab completion in bash or PowerShell", `# SYNOPSIS

cmarkfind completion bash|powershell

cmarkfind completion bash|powershell -install | -uninstall | -check

# DESCRIPTION

Write a completion script for a shell. It completes the verbs, indexer's
subverbs, each verb's options, the help topics, and file names where a file is
wanted (-db and the arguments of fill). The lists come from
the verbs themselves (see cmarkfind-verbs(7)), so a new verb or option is
completed with no change to the script generator.

With no option the script goes to standard output. Load it for one session:

    eval "$(cmarkfind completion bash)"
    cmarkfind completion powershell | Out-String | Invoke-Expression

-install does that for every new session. For bash it writes
$XDG_DATA_HOME/bash-completion/completions/cmarkfind (under ~/.local/share when
XDG_DATA_HOME is not set) and adds one line to the file a new shell reads,
~/.bashrc, or on macOS the first of ~/.bash_profile, ~/.bash_login and
~/.profile that exists; the line is what makes it work where no loader reads the
completions directory, as in macOS's bash 3.2. For PowerShell it writes
cmarkfind-completion.ps1 beside the profile (~/.config/powershell, or
Documents\PowerShell on Windows) and adds one line to Microsoft.PowerShell_profile.ps1.
The line is added once. An existing file that cmarkfind did not write is never
overwritten.

# OPTIONS

-install
: Write the script and have the shell load it.

-uninstall
: Remove the script if cmarkfind wrote it, and the line it added. Files
  cmarkfind did not write are left alone.

-check
: Say, one line each, whether the script is installed, current, and sourced by
  the startup file. It reads files only; for bash it ends with the command that
  asks the running shell.

-json
: Write the result as JSON: {"shell", "path"} for -install, {"shell", "removed"}
  for -uninstall and {"shell", "ok"} for -check.

# EXIT STATUS

0
: Done, or -check found everything in order.

1
: -uninstall found nothing of cmarkfind's to remove; -check found a problem.

2
: No shell, a shell other than bash or powershell (pwsh is accepted), or more
  than one of -install, -uninstall and -check.

66
: No home directory could be found.

73
: A file that cmarkfind did not write is in the way, or the script's directory
  cannot be made.

74
: The startup file could not be read or written.

77
: The system refused access.

See cmarkfind-exit-status(7).

# SEE ALSO

cmarkfind(1), cmarkfind-verbs(7)
`},
	{"query", "the search syntax", `# DESCRIPTION

A query is a Lucene-style string, searched over each page's title, description
and body.

    oberon compiler          both words (AND is implied)
    oberon OR modula         either word
    oberon NOT pascal        the first and not the second (-pascal is the same)
    "shallow water"          the words next to each other, in order
    compil*                  words that start with compil
    title:oberon             the word in the title only (also description:, body:)
    (oberon OR modula) -tide groups
    author:doiel             pages whose author field has the word (see below)
    keywords:"static sites"  all the words, in the field's values
    datepublished:2026-06    a date field: the month (also 2026, 2026-06-15)
    created:[2026-01 TO 2026-06]   from January 1 to June 30; { and } exclude a bound
    created:[2026-01 TO 2026-07}   the same first half: } drops all of July
    created:[2025 TO *]      * is no bound

A field of a page's front matter can be searched when the page's set maps it as
fielded (cmarkfind-set(7); keywords and author are by default). The clause finds
the pages whose field has every word you wrote, in any of its values; a phrase
asks for all of its words and a trailing * makes the last a prefix. A clause on a
field no set maps is read as words: note:text is the words note and text. A clause
on a field one searched set maps and another does not matches nothing in the
other, and is not an error. A clause on a field selects pages and does not rank
them; the words of the text do. A date field (cmarkfind-set(7)) is queried with a
date or a range of dates, in the forms YYYY, YYYY-MM and YYYY-MM-DD: a year or a
month is the whole period, [ and ] include a bound, { and } exclude it, and
an excluded year or month drops all of it ({2026-01 TO 2026-06} is February to
May). A page with no date in the field is in no range. A range that cannot be read
is read as words. Field names do not depend on case.

Case does not matter, nor does the spelling of an accent or a letter form: an
accent written as a combining mark, a ligature, a full-width letter and the
German sharp s match their plain forms (accents are not removed).

Chinese and Japanese are written without spaces, so each Han, Hiragana, Katakana
or Bopomofo character is a word of its own and a query of several is the phrase
of them: 東京都 finds the pages that have those three characters in a row, and
that includes 東京都 inside a longer run of text. There is no dictionary; a
search finds the characters you wrote, in order, and does not know where the
words of a sentence begin and end. Korean is written with spaces and its words
are indexed as written, with the particle attached (한국어를). A Korean word of
two or more syllables in a query is therefore read as a prefix: 한국어 finds
한국어를, 한국어는 and 한국어. A word in quotation marks is not (the phrase "한국어"
finds only the word 한국어), and a single syllable is not either. Thai, Lao,
Khmer and Burmese are not segmented: a run of letters between spaces is one
word, so a word in the middle of a clause cannot be found, only the start of
it with a prefix (ภาษา*).

A title match counts for more than a description match,
and a description match for more than one in the body (bm25 with weights 4, 2
and 1). Hits that rank the same are put in the order bookmarked, read, own, toc
pages, then by address.

Text that is not valid query syntax (an unbalanced quote, a stray operator) is
searched as plain words, so a typo returns hits and not an error; only a query
over the size limit is refused (exit 2). Words of another search engine's
syntax that this one does not have, such as NEAR(a b), ^word, a "phrase"~3 or
fuzzy word~, are read as the words they are made of. Pages marked gone are not
searched. The text shown with a hit is the 14 words of the page that hold the
most matches, each match in [brackets].

# EXAMPLES

    cmarkfind search '"shallow water" NOT tide'
    cmarkfind search -- -dash

# SEE ALSO

cmarkfind-search(7), cmarkfind-corpus(7)
`},
	{"corpus", "the file cmarkfind keeps", `# DESCRIPTION

The corpus is one SQLite3 file. It holds, for each page, its address, site,
title, description, date, body, a hash of its content, the ETag and
Last-Modified the site sent, when it was fetched and last checked, its tier, and
when it was found gone. A search index over title, description and body does the
searching; one index is built for each site (cmarkfind-set(7)) after the fill
that changed it and kept in a folder beside the file (cmarkfind-indexer(7)). Nothing leaves the machine when you search.

The file is named, in this order, by -db FILE, by the CMARKFIND_DB variable, or
it is cmarkfind/corpus.db in your user data directory. fill creates it; search
and stats need it to exist. Several programs may open it at once (WAL mode), and
cmarkbrowser searches and fills the same file.

The tier says how a page came in: own (a site on disk), toc (a table of contents
read over the web), read (a page you read in cmarkbrowser) or bookmarked. It
breaks ties between hits that rank the same.

The file carries a schema version. A file from an older cmarkfind is upgraded in
place (schema 5 drops the old FTS5 table; the file keeps its size until you run
VACUUM on it); a file from a newer one is refused (exit 65), and the file is not
changed.

Page text comes from sites you do not control. Search results show it as text
only: no link, image, HTML or terminal hyperlink in it is made live.

# SEE ALSO

cmarkfind-fill(7), cmarkfind-search(7), cmarkfind-stats(7), cmarkfind-forget(7)
`},
	{"exit-status", "what the exit codes mean", `# DESCRIPTION

cmarkfind uses the exit codes of the workspace convention. With -json a failure
is also written to standard output as {"error": "...", "class": "...", "code": N}.

# EXIT STATUS

0
: Success.

1
: The answer is no: search or search-set found nothing, or every set is ignored; forget's SITE or unexclude's PREFIX
  had nothing to act on; robots.txt forbids the table of contents; completion
  -uninstall found nothing, or -check found a problem; indexer discover found
  no published index; fill of a site whose set is a mirror or reference.

2
: Bad command line: unknown verb, option or topic, missing argument, bad value;
  a query is too large (over 1,024 bytes, 64 clauses or 8 levels of parentheses);
  a set name that fits more than one set (the http and https of one host).

65
: The file is not a corpus or has a newer schema; a source is malformed; an
  index is damaged (a file does not match its digest, or the manifest is wrong);
  a site's cmarkfind.json is wrong; an index to add or mirror fails verification;
  a published index has a lower generation than the one held (a rollback).

66
: A folder, the corpus (for search and stats) or a table of contents is missing;
  a set is not known; an index is missing (no manifest.json in its folder), or
  a site publishes none (indexer add).

69
: The site cannot be reached.

70
: A bug.

73
: The corpus file or its directory, or an index's directory, cannot be created;
  completion's script or its directory cannot be created, or a file cmarkfind did
  not write is in the way; indexer add of a name that is already a set; server on a port that is in use.

74
: A read or write failed part way: completion's startup file, or a server setting.

75
: The corpus is locked by another program; try again.

77
: The system refused access, or the port server was asked for.

78
: The index folder (CMARKFIND_INDEX, or the folder beside the corpus) belongs to
  another corpus. Give each corpus a folder of its own.

# SEE ALSO

cmarkfind(1), cmarkfind-corpus(7)
`},
}

// topicPage is the section 7 page for t, with its placeholders filled.
func topicPage(t Topic) string {
	src := fmt.Sprintf("---\ntitle: {app_name}-%s\nsection: 7\nheader: user manual\nfooter: version {version} {release_hash}\ndate: {release_date}\nauthor: R. S. Doiel\n---\n\n# NAME\n\n{app_name}-%s — %s\n\n%s",
		t.Name, t.Name, t.Summary, t.Body)
	return cmarkfind.FmtHelp(src, appName, cmarkfind.Version, cmarkfind.ReleaseDate, cmarkfind.ReleaseHash)
}

// helpTopic writes the page for name, or the index for "index". An unknown
// topic is a usage error that names the index.
func helpTopic(w io.Writer, name string, asJSON bool) error {
	if name == "index" {
		if asJSON {
			type item struct {
				Name    string `json:"name"`
				Summary string `json:"summary"`
			}
			var list []item
			for _, t := range Topics {
				list = append(list, item{t.Name, t.Summary})
			}
			b, _ := json.Marshal(map[string]any{"topics": list})
			fmt.Fprintf(w, "%s\n", b)
			return nil
		}
		width := 0
		for _, t := range Topics {
			width = max(width, len(t.Name))
		}
		for _, t := range Topics {
			fmt.Fprintf(w, "%-*s  %s\n", width, t.Name, t.Summary)
		}
		return nil
	}
	for _, t := range Topics {
		if t.Name == name {
			fmt.Fprint(w, topicPage(t))
			return nil
		}
	}
	return fmt.Errorf("%w: no help for %q (cmarkfind help index lists the topics)", ErrUsage, name)
}
