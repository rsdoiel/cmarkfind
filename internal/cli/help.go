package cli

/** HelpText is the cmarkfind(1) page shown by `cmarkfind -help`. The
 * placeholders {app_name}, {version}, {release_hash} and {release_date} are
 * filled by cmarkfind.FmtHelp.
 *
 * Example:
 *   fmt.Print(cmarkfind.FmtHelp(cli.HelpText, "cmarkfind", cmarkfind.Version, cmarkfind.ReleaseDate, cmarkfind.ReleaseHash))
 */
const HelpText = `---
title: {app_name}
section: 1
header: user manual
footer: version {version} {release_hash}
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name} — a personal search engine for the Markdown web

# SYNOPSIS

{app_name} [-json] VERB [OPTIONS] ARGS

{app_name} -help | -version | -license

# DESCRIPTION

{app_name} builds an index set for each site you care about and searches them
locally. An index set is built from the Markdown pages a site's table of
contents (/.well-known/toc.opml) lists, read from a folder on disk or over the
web, or it is the index a site publishes, downloaded or referenced. A search
reads the index sets that are not ignored with a Lucene-style query language and
sends nothing anywhere; a referenced set only fetches the index files it lacks
from its publisher. One SQLite file, the index file, records the index sets; the
indexes are folders in the index directory. cmarkfind.yaml names both (see
CONFIGURATION).

# CONFIGURATION

Every verb but init, help and completion reads cmarkfind.yaml, in the first of
these directories: the one the CMARKFIND_DIR variable names; .cmarkfind in the
working directory, when it is there (that one only, never a parent's); else
cmarkfind in your user data directory. That one file is read and no other, and a
key it leaves out has its default: index_file (index.db), index_dir (index) and,
under server, the service's settings (cmarkfind-server(7)). Paths are relative
to the file's directory; ~ and variables are not expanded.

In your user data directory the file need not be there. In any other directory
it must be (exit 66; init writes it), so that a mistyped CMARKFIND_DIR makes no
empty index. A file with an unknown key or a refused value is exit 78.

# VERBS

init
: Write a starting configuration file, cmarkfind.yaml, in the directory the
  CMARKFIND_DIR variable names, else .cmarkfind in the working directory when
  there is one, else cmarkfind in the user's data directory. A file that is
  there is left as it is. See
  cmarkfind-init(7).

indexer build [OPTIONS] SOURCE | FOLDER SITE-URL
: Build an index set from the pages a site's table of contents lists. SOURCE is
  a folder (a site on disk, nothing fetched) or an http:// or https:// address
  (the site's address, or its toc.opml). Every page is read each time and the
  index set is built from what was read; a page the table of contents no longer
  lists is not in it, and nothing of the pages is kept afterwards. Options:
  -pause DURATION (between requests to one host, default and least 1s),
  -max-pages N. The build stops, and leaves a held index set as it was, when
  the site answers 429 or 503, or 3 requests in a row fail (exit 69).
  -name NAME builds the Markdown files of a folder that has no outline as the
  index set NAME, with the addresses collection://NAME/path; given a file,
  -name builds the pages that Markdown document links to, dropping only the host
  that stops answering. A folder's second
  argument, SITE-URL, is the address the site is published at, such as
  https://example.org/ or https://example.org/blog/; every page is indexed under
  it, whatever the outline lists. Without it a relative link in the outline is
  read as under http://site.local/ and the build warns. Whether a web build obeys
  robots.txt and the User-Agent it sends are settings of the indexer (indexer
  robots, indexer user-agent).

search [OPTIONS] QUERY...
: Search every index set that is not ignored and merge the answers. QUERY is words, "phrases", AND, OR, NOT and word*; text
  that is not valid query syntax is searched as plain words. Prints each hit's
  title, address and tier, and the matching text; the count and how many pages
  were searched go to standard error. Options: -limit N (default 10), -json.
  Use -- before a query that starts with a dash.

search-set [OPTIONS] SET QUERY...
: Search one index set, ignored or not; options as search. See
  cmarkfind-search-set(7).

list [INDEX-SET]
: Name the index sets, or say what one holds. See cmarkfind-list(7).

indexer build SOURCE | delete INDEX-SET | download SITE | reference SITE | replace INDEX-SET
indexer refresh [SET] | validate [SET]
indexer ignore SET | unignore SET | fields [-reset] SET [FIELD=ROLE...]
indexer robots [on|off|default] | user-agent [TEXT|default]
: Make, remove and keep index sets: build reads a site or folder, delete removes
  an index set, download keeps a copy of the index a site publishes, reference
  keeps only its manifest, replace makes a built one again from the folder it
  was built from, refresh reads a manifest again, validate checks the files of
  an index, robots and user-agent show or set how a web
  build treats a site, ignore leaves one out of search (search-set
  still reaches it) and fields shows or sets how it reads front matter. The indexes
  are kept in the index directory, index_dir. See cmarkfind-indexer(7).

discover SITE
: Say what a site offers (its /.well-known/ files, published index, sitemaps,
  OpenSearch description and feeds), what its robots.txt says and whether that
  refuses a build, and how many documents it has; nothing is changed. See
  cmarkfind-discover(7).

server | server port N | server show
: Run a search service, for this machine only (127.0.0.1) unless the address
  setting says otherwise: Markdown, HTML and
  JSON results with paging, an OpenSearch description for a browser's search
  box (named by a Link header on every response, for clients that read
  Markdown), and, unless turned off, version and the list of sets. port N runs
  it once on one port; show lists the configuration in force. Its settings (port,
  address, hosts, concurrency, results, css, info, title) are under server in
  cmarkfind.yaml. See cmarkfind-server(7).

indexer delete [OPTIONS] INDEX-SET
indexer delete -all
: Delete an index set (named as for indexer build, or as list shows it) with
  its index, or every index set. It also removes what a first download of
  INDEX-SET left unfinished. -dry-run says what would go and deletes nothing.
  Exit 1 when INDEX-SET names nothing.

completion bash|powershell | install SHELL | uninstall SHELL | check SHELL
: Write a tab-completion script for bash or PowerShell, or install it, remove it
  or check it. See cmarkfind-completion(7).

help [TOPIC]
: Show this page, or one topic's page. help index lists the topics: one for
  each verb, and query, db and exit-status. Each is also a manual page of
  section 7, cmarkfind-TOPIC(7).

# OPTIONS

-help, -version, -license
: Show the help, the version or the license.

-json
: On every verb, before it or after it, write the result as JSON on
  standard output. A failure is
  then also written there as {"error": "...", "class": "...", "code": N}.

# EXIT STATUS

0
: Success.

1
: search or search-set found nothing, or every set is ignored; indexer delete's INDEX-SET had nothing to
  act on; robots.txt forbids the table of contents, or every page
  it lists; completion uninstall found
  nothing, or completion check found a problem.

2
: Bad command line: unknown verb or option, missing argument, bad value; a
  query is too large.

65
: The file is not an index file or has a newer schema; a source is malformed; an
  index is damaged.

66
: A folder, the index file (for search and list), a table of contents, an index
  or a set is missing, or cmarkfind.yaml in a directory that must have it.

69
: The site cannot be reached. A build in which some pages failed finishes, prints
  its counts and exits with the class of the first failure.

73
: The index file or its directory cannot be created; completion cannot write its
  script.

74
: A read or write failed part way (completion's startup file).

75
: The index file is locked by another program; try again.

77
: The system refused access.

78
: cmarkfind.yaml cannot be used, or the index directory belongs to another index
  file (give each index file its own, with index_dir).

70
: A bug.

# EXAMPLES

    {app_name} indexer build ~/Sites/example.org https://example.org/
    {app_name} indexer build https://rsdoiel.github.io
    {app_name} search oberon compiler
    {app_name} search -json '"shallow water"' | jq .
    {app_name} list
    {app_name} indexer delete ~/Sites/example.org

# SEE ALSO

cmarkfind-indexer-build(7), cmarkfind-indexer-delete(7), cmarkfind-list(7), cmarkfind-discover(7), cmarkfind-search(7), cmarkfind-search-set(7), cmarkfind-indexer(7), cmarkfind-server(7),
cmarkfind-completion(7), cmarkfind-query(7),
cmarkfind-db(7), cmarkfind-exit-status(7)

markdownweb, cmarkbrowser, BonBon (Dave Winer)
`
