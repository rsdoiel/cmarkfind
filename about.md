---
title: cmarkfind
abstract: |-
  cmarkfind is a personal search engine for the Markdown web. It builds an index set for each site from the pages a site's table of contents (toc.opml) lists, on disk or over the web, or downloads or references the index a site publishes, and searches them locally with a partitioned index (BM25 ranking, phrases, Unicode and CJK aware). One SQLite3 index file records the index sets, and cmarkbrowser searches the same index file.
authors:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903



repository_code: https://github.com/rsdoiel/cmarkfind
version: 0.0.4
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go

keywords:
  - personal search engine
  - Markdown
  - CommonMark
  - front matter
  - Markdown Web

date_released: 2026-12-04
---

About this software
===================

## cmarkfind 0.0.4

- indexer build -name NAME FILE.md builds an index set from the pages a Markdown document links to, such as a bookmarks file
- discover is as polite as a build and reports robots.txt, rate limit headers, gzipped and host-root sitemaps, and an estimate of the time a build or download takes
- a web build shows its progress on standard error
- a published index is read at the site's pace: downloads, refreshes, replaces and searches of referenced sets read robots.txt and ask at most once a second; a site's answers (429, 503, a failing robots.txt, 3 failures in a row) stop a run, which keeps the index set held (exit 69); indexer build -pause under 1s is now exit 2
- no file is fetched twice without need; indexer delete removes unfinished downloads and takes a set by the name list shows
- a web build that robots.txt allows no page of now exits 1
- server: a search that has to fetch never delays one that does not
- a folder reached through a symbolic link is built; programs that embed cmarkfind can follow and cancel a download; needs markdownweb v0.0.12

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
- github.com/rsdoiel/markdownweb >= 0.0.12
- github.com/glebarez/go-sqlite >= 1.23.0


## Software Suggestions

- CMTools >= 0.0.46
- Pandoc >= 3.9
- GNU Make >= 3


