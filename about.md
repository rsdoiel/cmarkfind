---
title: cmarkfind
abstract: |-
  cmarkfind is a personal search engine for the Markdown web. It builds an index set for each site from the pages a site's table of contents (toc.opml) lists, on disk or over the web, or downloads or references the index a site publishes, and searches them locally with a partitioned index (BM25 ranking, phrases, Unicode and CJK aware). One SQLite3 index file records the index sets, and cmarkbrowser searches the same index file.
authors:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903



repository_code: https://github.com/rsdoiel/cmarkfind
version: 0.0.3
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go

keywords:
  - personal search engine
  - Markdown
  - CommonMark
  - front matter
  - Markdown Web

date_released: 2026-12-01
---

About this software
===================

## cmarkfind 0.0.3

- the verbs are regrouped, and the old names are gone with no aliases: fill is indexer build (a web build takes the site once, a folder takes its published address as the second argument), forget is indexer delete, indexer add is indexer download and -reference is indexer reference; new indexer replace, ignore, unignore, fields, robots and user-agent; discover SITE is a top-level verb that reports a site's well-known files, index, sitemaps, OpenSearch description, feeds and a document estimate; list replaces set list, set show, stats and verbs
- nothing is stored but the index: schema 9 drops the pages, excluded, attempts and sites tables, a build reads the whole site every time (-batch, -every and -until-done are gone) and exclude, unexclude, pin, unpin, tag and untag are removed; an older cmarkfind or cmarkbrowser exits 65 on the file, so install cmarkfind and cmarkbrowser together
- -json is a global option, completion install, uninstall and check are subverbs, and the help topics and pages use the index set vocabulary
- RFC 822 dates are read in front matter and queries; the server's /sets and /stats pages write nothing

## Authors

- [R. S. Doiel](https://orcid.org/0000-0003-0900-6903)






cmarkfind is a personal search engine for the Markdown web. It builds an index set for each site from the pages a site's table of contents (toc.opml) lists, on disk or over the web, or downloads or references the index a site publishes, and searches them locally with a partitioned index (BM25 ranking, phrases, Unicode and CJK aware). One SQLite3 index file records the index sets, and cmarkbrowser searches the same index file.

- [License](https://www.gnu.org/licenses/agpl-3.0.txt)
- [Code Repository](https://github.com/rsdoiel/cmarkfind)
  - [Issue Tracker](https://github.com/rsdoiel/cmarkfind/issues)

## Programming languages

- Go




## Software Requirements

- Go >= 1.27.4
- github.com/rsdoiel/markdownweb >= 0.0.10
- github.com/glebarez/go-sqlite >= 1.23.0


## Software Suggestions

- CMTools >= 0.0.46
- Pandoc >= 3.9
- GNU Make >= 3


