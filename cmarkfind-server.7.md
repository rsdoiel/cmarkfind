---
title: cmarkfind-server
section: 7
header: user manual
footer: version 0.0.4 9e49484
date: 2026-12-04
author: R. S. Doiel
---

# NAME

cmarkfind-server — run a search service for this machine only

# SYNOPSIS

cmarkfind server [-json]

cmarkfind server port [-json] N

cmarkfind server set NAME VALUE

cmarkfind server show [-json]

# DESCRIPTION

server answers searches over the web, so a browser, cmarkbrowser or a script can
search the index sets. By default it is for this machine and no other: it listens
on 127.0.0.1 only and answers only requests made for localhost or 127.0.0.1 with
the port it listens on. The address and hosts settings, below, open it to a
network. Always, it sends no CORS header, answers GET and HEAD only, and never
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
release date and hash; /stats says the settings (and which are stored), how long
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

server port N runs the service once on port N (0 takes a free port) and stores
nothing. server set NAME VALUE stores a setting in the index file, to take effect
the next time the server starts, and default as VALUE removes it. server show
lists them. The settings are:

port
: The port, 0 to 65535, default 8900. A stored 0 takes a free port each time.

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
  address is this machine's, off for any other address until it is set to on.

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
index file; 73 when the address is not one of this machine's, the port is in use or the listener cannot be made; 77 when the
system refuses the port (those below 1,024, for an ordinary user); 74 when a
setting cannot be written. A failed request is an HTTP status, never the exit
status. See cmarkfind-exit-status(7).

# EXAMPLES

    cmarkfind server show
    cmarkfind server set results 50
    cmarkfind server set css https://example.org/site.css
    cmarkfind server set info off
    cmarkfind server set title wren-notes
    cmarkfind server set address 0.0.0.0
    cmarkfind server set hosts harvey.local,harvey.lan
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
