---
title: cmarkfind
abstract: |-
  cmarkfind is a personal search engine for the Markdown web. It builds an index set for each site from the pages a site's table of contents (toc.opml) lists, on disk or over the web, or downloads or references the index a site publishes, and searches them locally with a partitioned index (BM25 ranking, phrases, Unicode and CJK aware). One SQLite3 index file records the index sets, and cmarkbrowser searches the same index file.
authors:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903



repository_code: https://github.com/rsdoiel/cmarkfind
version: 0.0.2
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go

keywords:
  - personal search engine
  - Markdown
  - CommonMark
  - front matter
  - Markdown Web

date_released: 2026-11-28
---

About this software
===================

## cmarkfind 0.0.2

- Search reads a partitioned index (BM25 ranking, phrases, field and date queries, Unicode and CJK aware) and no longer SQLite FTS5; the corpus schema is now 7 and older files are upgraded in place, so a cmarkbrowser from before this release exits 65 on the file: move to this cmarkfind first
- every site or folder is an index set with its own index; search merges them, search-set reads one, set list, show, ignore, unignore and fields manage them; fill -name reads a folder of notes as a collection
- published indexes: indexer discover, add (a mirror, or -reference for the manifest only) and refresh read a site's own index from /.well-known/cmarkfind.json or /cmarkfind/; server is a search service for this machine only (Markdown, HTML or JSON)
- front matter is kept and searchable (author:doiel, date ranges), facets are opt-in, and pin, unpin, tag and untag curate results
- fill -site-url, verbs, completion; Go callers get corpus.SearchIndex, SearchOptions.Extra and remote.OpenIndex
- markdownweb v0.0.7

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
- github.com/rsdoiel/markdownweb >= 0.0.7
- github.com/glebarez/go-sqlite >= 1.23.0


## Software Suggestions

- CMTools >= 0.0.45b
- Pandoc >= 3.9
- GNU Make >= 3


