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
	{"indexer-build", "read a site's pages and build its index set", `# SYNOPSIS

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
`},
	{"search", "search the index sets", `# SYNOPSIS

cmarkfind search [OPTIONS] QUERY...

# DESCRIPTION

Search the index sets and print the hits as a Markdown list: each is a link
(title as the text, address as the target, with #heading added when the match is
under a heading below the page's title), then a line with its tier, then
the matching text with the matched words in
**bold**. The output can be saved as a .md file or read in cmarkbrowser. -json
has the same facts for programs. The count and how many pages were searched go to standard error.
QUERY is words, "phrases", AND, OR, NOT, -word, word* and title:word; see
cmarkfind-query(7). Text that is not valid query syntax is searched as plain
words. The search reads the index of every set that is not ignored
(cmarkfind-list(7)), each set alone, and merges the answers by reciprocal rank
fusion, so a small site's best page is not buried by a large site's several
matches. A set's index is made by indexer build (cmarkfind-indexer(7)); a set
whose index is missing is left out and a warning says so. To search one set only,
see cmarkfind-search-set(7).

A set can define facets (cmarkfind-list(7)). When the sets searched define some and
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

1 when nothing matches, or every set is ignored; 66 when there is no index file yet.
See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind search oberon compiler
    cmarkfind search -json '"shallow water"' | jq .

# SEE ALSO

cmarkfind(1), cmarkfind-query(7), cmarkfind-db(7)
`},
	{"indexer", "build, delete, download, reference, replace, refresh, check and set up index sets", `# SYNOPSIS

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
`},
	{"init", "write a starting configuration file", `# SYNOPSIS

cmarkfind init [-json]

# DESCRIPTION

init writes a starting configuration file, cmarkfind.yaml, and prints its
path. The directory is the first of: the CMARKFIND_DIR variable (made when it
is not there), a .cmarkfind directory in the working directory, and cmarkfind
in the user's data directory. A file that is there is never changed: init says
so and exits 0. With -json the result is {"file": PATH, "written": BOOL}. init
takes no argument.

The file names the index file (index_file), the directory of the indexes
(index_dir) and, under server, the service's settings. Paths are relative to
the file's directory; ~ and variables are not expanded.

indexer build writes the same file when it makes the default directory.

# EXIT STATUS

0, also when the file is there; 2 for an argument or option it does not take;
73 when the directory or file cannot be made; 77 when the system refuses it.
See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind init
    CMARKFIND_DIR=/media/search cmarkfind init
    mkdir .cmarkfind && cmarkfind init

# SEE ALSO

cmarkfind(1), cmarkfind-server(7), cmarkfind-db(7)
`},
	{"server", "run a search service for this machine only", `# SYNOPSIS

cmarkfind server [-json]

cmarkfind server port [-json] N

cmarkfind server show [-json]

# DESCRIPTION

server answers searches over the web, so a browser, cmarkbrowser or a script can
search the index sets. By default it is for this machine and no other: it listens
on 127.0.0.1 only and answers only requests made for localhost or 127.0.0.1 with
the port it listens on. The address and hosts settings, below, open it to a
network. The settings are under server in cmarkfind.yaml. Always, it sends no CORS header, answers GET and HEAD only, and never
changes the index file or builds an index. No login, no TLS: anyone who can
reach it can search it, so on a network use it only inside one you trust. It prints listening on and its address as its first line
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

A search that has to fetch from a published index never holds up one that does
not. Without set, a search fetches nothing: a referenced set that lacks a file
it wants is left out, named on the page (leftOut in JSON) with a link to the
search of that set alone. A search that names a referenced set fetches what it
lacks, one request a second or slower, and is waited for however long it takes;
what it fetches is kept, so the set then answers in searches without set that
want the same files. cmarkfind indexer download keeps all of a set instead.

Unless the info setting is off, /version says the program's name, version,
release date and hash; /stats says the settings (and where each came from), how long
the server has run, how many requests it answered by class, how many searches
ran and were turned away because it was busy, and how many sets and pages the
index file records; and /sets lists the sets by the name set takes, with their source,
pages and whether they are ignored or built. A set's name is its site key, which
for a folder you built is the folder's path: turn info off if other users of
this machine should not see it.

Searches are limited: concurrency of them at once and, beside those, 2 that
have to fetch (a further one of either is 503 with Retry-After), a request line of 8 KiB, headers of 16 KiB, and time to send a
request. The HTML pages have no style of their own, so the browser's applies;
the css setting adds one stylesheet link.

The settings are keys under server in cmarkfind.yaml, which is in the directory
the CMARKFIND_DIR variable names, else .cmarkfind in the working directory, else
cmarkfind in your user data directory (cmarkfind-init(7) writes a starting one).
They are read when the server starts:

    index_file: index.db
    index_dir: index
    server:
      address: 0.0.0.0
      hosts: [harvey.local]
      port: 8900

server port N runs the service once on port N (0 takes a free port). server show
lists the configuration in force, with the file it read and, for each setting,
whether it is from the file or the default; it needs no index file, so a service
can be set up before it has one. A key that is not one of these, or a value that
is refused, is exit 78 for every verb that reads the file. The settings are:

port
: The port, 0 to 65535, default 8900. 0 takes a free port each time.

address
: The IP address to listen on, IPv4 or IPv6 (a name is not looked up), default
  127.0.0.1, this machine only. An address of one of this machine's interfaces
  (192.168.1.20) listens there only; 0.0.0.0 listens on every interface. Any
  other address than loopback makes the service reachable by the machines on that
  network, and server says so on standard error when it starts. The service
  answers a request for that address, when it is one address and not 0.0.0.0.

hosts
: Host names the service answers beside localhost and 127.0.0.1, a comma
  separated list of up to 16 names or addresses, default none. A name without a
  port is answered with the port the service listens on (harvey.local is
  harvey.local:8900); NAME:PORT is answered exactly as written, for a proxy that
  listens on another port. The Host header is the check that keeps a web page on
  another site from reaching the service through your browser, so a name that
  something else could point at this machine does not belong here. Behind a proxy
  that sends the client's Host, list the name clients use; a proxy that sends
  127.0.0.1 and the port needs no entry.

concurrency
: Searches at once, 1 to 256, default the number of CPUs (at least 2).

results
: The most hits on a page, 1 to 1000, default 100.

css
: A stylesheet to link from the HTML pages: an http or https address, or a path
  starting with a slash. The page's content security policy allows that one
  place for styles and nothing more. Default none.

info
: on or off: whether /version, /stats and /sets answer. Default on while the
  address is this machine's, off for any other address unless the file says on.

title
: The service's name, 1 to 16 characters of plain printable ASCII (no quote,
  apostrophe, backslash, angle bracket or ampersand, and no space at either end).
  Default cmarkfind. It is the name a browser offers in "Add NAME" for the search
  box, and it is in the description, the title of the Link header and of the
  HTML discovery link, and the heading of the search page. Give each cmarkfind
  on a network a title of its own, a host or a project, so that the names differ.

# OPTIONS

-json
: Write the result as JSON (the first line, and show).

# EXIT STATUS

2 for a bad sub-verb or port; 66 when there is no index file, or no
cmarkfind.yaml in a directory that must have it; 78 for a file that cannot be
used; 73 when the address is not one of this machine's, the port is in use or the listener cannot be made; 77 when the
system refuses the port (those below 1,024, for an ordinary user). A failed request is an HTTP status, never the exit
status. See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind server show
    cmarkfind server
    cmarkfind server port 0

# BEHIND A PROXY

A proxy on the same machine, such as webserver (wsfn) or nginx, may send the
service's own Host (127.0.0.1 and its port) and set X-Forwarded-Host and
X-Forwarded-Proto. The addresses in /opensearch.xml then name the host and the
scheme the client used (the first value when proxies are chained) and not
127.0.0.1. The two headers are read only from a connection that comes from this
machine, and only when well formed: a host name or address with an optional
port, and http or https; anything else is ignored. A client on the network
cannot change the description by sending them.

# SEE ALSO

cmarkfind(1), cmarkfind-search(7), cmarkfind-query(7), cmarkfind-indexer(7), cmarkfind-exit-status(7)
`},
	{"discover", "say what a site offers and how many documents it has", `# SYNOPSIS

cmarkfind discover SITE

# DESCRIPTION

discover asks a site what it offers, so that the right way to build its index set
can be chosen, and changes nothing: no database is opened or made and no index
file is fetched, only the manifest. SITE is a site address (https://example.org/)
or the address of a manifest.json; given a manifest address it reports the
index alone. For a site it reports, one fact to a line, the files it looked for
under /.well-known/ (toc.opml, cmarkfind.json and bonbon.json: found or not
found), the published index, the sitemaps (named by the host's robots.txt, else
sitemap.xml or sitemap.xml.gz in the site's folder and then at the host root;
gzipped ones are read), an OpenSearch description (a Link header or a link on
the home page, else /opensearch.xml), the RSS, Atom and JSON feeds (links on the
home page; else, when there is neither an outline nor a sitemap with documents,
the usual paths), and a guess at how many documents the site has: the
entries of toc.opml, else the URLs of the sitemaps, else the items of the feeds
(at least that many, since a feed lists recent items only), saying which gave it.
Only the site's own origin is asked.

It also reports the rate limit headers of the answers (Retry-After, RateLimit,
RateLimit-... and X-RateLimit-...), one line to a name, with the value as sent
and the last answer that sent it, and does not interpret them. With none it says
rate limits are not stated in the response headers. The headers of robots.txt,
of a redirect and of an answer that was waited out are not seen.

Last it estimates the time. A build line gives the requests of an indexer build
(robots.txt, toc.opml, the outlines it includes, and its pages on the site that
may be asked for) and their time: for each, the 1s wait (or the Crawl-delay when
longer and obeyed) and the median time a request of this discover took. It
assumes the default -pause. With includes the figures are lower bounds, since
what an include lists is not read. With no toc.opml it says that indexer build
cannot build the site today, and gives the pages of a sitemap or feed only as
what that many pages would take. A download line gives the same for indexer
download of a published index: robots.txt, cmarkfind.json, the manifest and a
request for each file, always at the Crawl-delay, with the least size. No build
estimate is given when robots.txt refuses a build or the run was stopped.
Redirects and retries are not counted. A manifest address gets no estimate.

Before those it says what the host's robots.txt says to cmarkfind: found or not,
the Crawl-delay, each disallowed path (the first 20, then how many more), how
many toc.opml entries on the site are disallowed, and, when it would refuse a
build, why: the toc.opml is disallowed, every entry of a toc.opml with no
includes is disallowed, or the Crawl-delay is over 30s. With
indexer robots off the rules are reported and said not to be obeyed.

discover is as polite as a build: it reads robots.txt first, waits a second or
more between requests, and does not ask for what the rules disallow, which it
lists as not asked (cmarkfind.json and the manifest are read whatever Disallow
says). With a Crawl-delay over 30s it asks for nothing more. An answer that
stops a run (cmarkfind-indexer(7)) ends it: what was found so far is printed and
the exit status is 69.

For the index, discover reads /.well-known/cmarkfind.json at the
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
: Write the result as JSON: the index keys as before, and well_known, sitemaps,
  opensearch, feeds, documents and robots (found, status, obeyed,
  crawl_delay_seconds, allow, disallow with every path, toc_entries,
  toc_disallowed, and build_refused when a build would be refused). rate_limits lists
  each rate limit header (name, value, status, address). build_estimate,
  download_estimate and pages_estimate give pages, requests, pause_seconds,
  request_seconds, seconds and at_least (download_estimate bytes too), and
  no_build says why there is nothing to build from.

# EXIT STATUS

1 when the site offers nothing to build from (no index, no toc.opml, no sitemap
and no feed; a site that offers only a search service is one, and so is one
whose cmarkfind.json names a manifest that is missing), or when robots.txt
allows no way to build or download, 2 for a missing or
bad address, 65 when its cmarkfind.json or manifest is wrong (another origin, an
"index" that is empty or not a string, not a manifest.json, a repeated key, over
64 KiB, a format or analyzer this program does not know), and 69 when the site
cannot be reached or an answer stops the run. See cmarkfind-exit-status(7).

# EXAMPLES

    {app_name} discover https://example.org/
`},
	{"list", "list the index sets, or show one", `# SYNOPSIS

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

    {app_name} list
    {app_name} list rsdoiel.github.io
`},
	{"search-set", "search one set", `# SYNOPSIS

cmarkfind search-set [OPTIONS] SET QUERY...

# DESCRIPTION

Search one index set (cmarkfind-list(7)) and print the hits as search does
(cmarkfind-search(7)). The set is searched whether or not it is ignored, and
nothing from any other set is shown. SET is named as for indexer fields (cmarkfind-indexer(7)).

# OPTIONS

-limit N
: At most N hits. Default 10.

-json
: As search.

# EXIT STATUS

1 when nothing matches, 66 when SET is not a set, 2 when it fits more than one.
See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind search-set rsdoiel.github.io "OBNC AND Oberon Compiler"

# SEE ALSO

cmarkfind(1), cmarkfind-search(7), cmarkfind-query(7)
`},
	{"indexer-delete", "delete an index set, or all of them", `# SYNOPSIS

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
`},
	{"completion", "set up tab completion in bash or PowerShell", `# SYNOPSIS

cmarkfind completion bash|powershell

cmarkfind completion install bash|powershell

cmarkfind completion uninstall bash|powershell

cmarkfind completion check bash|powershell

# DESCRIPTION

Write a completion script for a shell. It completes the verbs, indexer's
subverbs, each verb's options and the help topics; where a file or folder is
wanted, as in the arguments of indexer build, the shell completes it as usual.
The lists come from
the verbs themselves , so a new verb or option is
completed with no change to the script generator.

With bash or powershell the script goes to standard output. Load it for one session:

    eval "$(cmarkfind completion bash)"
    cmarkfind completion powershell | Out-String | Invoke-Expression

install does that for every new session. For bash it writes
$XDG_DATA_HOME/bash-completion/completions/cmarkfind (under ~/.local/share when
XDG_DATA_HOME is not set) and adds one line to the file a new shell reads,
~/.bashrc, or on macOS the first of ~/.bash_profile, ~/.bash_login and
~/.profile that exists; the line is what makes it work where no loader reads the
completions directory, as in macOS's bash 3.2. For PowerShell it writes
cmarkfind-completion.ps1 beside the profile (~/.config/powershell, or
Documents\PowerShell on Windows) and adds one line to Microsoft.PowerShell_profile.ps1.
The line is added once. An existing file that cmarkfind did not write is never
overwritten.

# SUBVERBS

install
: Write the script and have the shell load it.

uninstall
: Remove the script if cmarkfind wrote it, and the line it added. Files
  cmarkfind did not write are left alone.

check
: Say, one line each, whether the script is installed, current, and sourced by
  the startup file. It reads files only; for bash it ends with the command that
  asks the running shell.

# OPTIONS

-json
: Write the result as JSON: {"shell", "path"} for install, {"shell", "removed"}
  for uninstall and {"shell", "ok"} for check.

# EXIT STATUS

0
: Done, or check found everything in order.

1
: uninstall found nothing of cmarkfind's to remove; check found a problem.

2
: No shell, a shell other than bash or powershell (pwsh is accepted), or no
  shell after install, uninstall or check.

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

cmarkfind(1)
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
fielded (cmarkfind-indexer(7); keywords and author are by default). The clause finds
the pages whose field has every word you wrote, in any of its values; a phrase
asks for all of its words and a trailing * makes the last a prefix. A clause on a
field no set maps is read as words: note:text is the words note and text. A clause
on a field one searched set maps and another does not matches nothing in the
other, and is not an error. A clause on a field selects pages and does not rank
them; the words of the text do. A date field (cmarkfind-list(7)) is queried with a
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

cmarkfind-search(7), cmarkfind-db(7)
`},
	{"db", "the index file cmarkfind keeps", `# DESCRIPTION

The index file is one SQLite3 file. It holds no page: for each index set it holds
the name, where it came from, its field mapping, whether it is ignored and the
state of its last build. The index of each set (cmarkfind-list(7)) is made when
the set is built and kept in a folder beside the file (cmarkfind-indexer(7));
that index holds the text that searches and snippets use. Nothing leaves the
machine when you search.

index_file in cmarkfind.yaml names the file, and index_dir the folder of the
indexes. The configuration file is in the directory the CMARKFIND_DIR variable
names, else .cmarkfind in the working directory (that one only, never a parent's:
a research workspace keeps its own), else cmarkfind in your user data directory,
where without a file the index file is cmarkfind/index.db. cmarkfind server show
says which was read. indexer build creates the index file (and its folder);
search and list need it to exist. Several programs may open it at once (WAL
mode); keep it on a local file system, not NFS or SMB.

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
`},
	{"exit-status", "what the exit codes mean", `# DESCRIPTION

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
