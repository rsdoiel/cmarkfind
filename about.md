---
title: cmarkfind
abstract: |-
  cmarkfind is a personal search engine for the Markdown web. It builds an index set for each site from the pages a site's table of contents (toc.opml) lists, on disk or over the web, or downloads or references the index a site publishes, and searches them locally with a partitioned index (BM25 ranking, phrases, Unicode and CJK aware). One SQLite3 index file records the index sets, and cmarkbrowser searches the same index file.
authors:
  - family_name: Doiel
    given_name: R. S.
    id: https://orcid.org/0000-0003-0900-6903



repository_code: https://github.com/rsdoiel/cmarkfind
version: 0.0.5
license_url: https://www.gnu.org/licenses/agpl-3.0.txt

programming_language:
  - Go

keywords:
  - personal search engine
  - Markdown
  - CommonMark
  - front matter
  - Markdown Web

date_released: 2026-12-09
---

About this software
===================

## cmarkfind 0.0.5

- breaking: one configuration file, cmarkfind.yaml, names the index file, the index folder and the server settings; -db, CMARKFIND_DB, CMARKFIND_INDEX and server set are removed
- the default index file is index.db: rename an existing corpus.db, or set index_file: corpus.db
- cmarkfind init writes a starting file; CMARKFIND_DIR, else ./.cmarkfind, else the user data directory says where it is
- server can serve a local network: address and hosts settings, forwarded headers from a proxy on the same machine
- server show needs no index file and says whether each value is from the file or the default; in JSON, stored is now from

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


