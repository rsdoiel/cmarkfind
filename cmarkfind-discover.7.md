---
title: cmarkfind-discover
section: 7
header: user manual
footer: version 0.0.5 e70f77e
date: 2026-12-09
author: R. S. Doiel
---

# NAME

cmarkfind-discover — say what a site offers and how many documents it has

# SYNOPSIS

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

    cmarkfind discover https://example.org/
