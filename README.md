
# cmarkfind

cmarkfind is a personal search engine for the Markdown web. It builds an index set for each site you read and searches them locally; a search sends nothing anywhere (a referenced index set only fetches the index files it lacks from its publisher). An index set is built from the pages a site's table of contents (`/.well-known/toc.opml`) lists, read from a folder on disk or over the web using [markdownweb](https://github.com/rsdoiel/markdownweb), or it is the index a site publishes, downloaded or referenced. [cmarkbrowser](https://github.com/rsdoiel/cmarkbrowser) searches the same index file.

~~~shell
cmarkfind indexer build https://rsdoiel.github.io
cmarkfind indexer build ~/Sites/example.org https://example.org/
cmarkfind search oberon compiler
cmarkfind list
~~~

A build reads the whole site every time and keeps nothing of its pages but the index. `search` reads every index set, `search-set NAME` reads one, and `indexer ignore NAME` leaves a near-duplicate copy out of a lookup. A folder of notes with no outline is built with `indexer build -name NAME FOLDER` and searched like any site, and so are the pages a Markdown document links to, such as a bookmarks file: `indexer build -name bookmarks bookmarks.md`. `indexer delete NAME` removes an index set. A site can publish its own index (`discover SITE` says what it offers, `indexer download SITE` keeps a copy that searches offline, `indexer reference SITE` keeps only the manifest), and `cmarkfind server` offers the index sets as a search service on this machine. `cmarkfind -help` is the manual; `cmarkfind help index` lists the topics (one for each verb, and the query syntax, the index file and the exit codes); `cmarkfind help TOPIC` shows one.

The index file is `cmarkfind/index.db` in your user data directory and the indexes are folders in `index/` beside it. A `cmarkfind.yaml` file can name others: it is read from the directory in `CMARKFIND_DIR`, else `.cmarkfind` in the working directory, else that same data directory. `cmarkfind init` writes a starting one.

### Authors

- Doiel, R. S.

## Related resources

- [Getting Help, Reporting bugs](https://github.com/rsdoiel/cmarkfind/issues)
- [LICENSE](https://www.gnu.org/licenses/agpl-3.0.txt)
- [Installation](INSTALL.md)
- [Manual](cmarkfind.1.md)
- Manual pages, one for each verb and topic:
  - [cmarkfind-init(7)](cmarkfind-init.7.md)
  - [cmarkfind-indexer-build(7)](cmarkfind-indexer-build.7.md)
  - [cmarkfind-search(7)](cmarkfind-search.7.md)
  - [cmarkfind-search-set(7)](cmarkfind-search-set.7.md)
  - [cmarkfind-list(7)](cmarkfind-list.7.md)
  - [cmarkfind-discover(7)](cmarkfind-discover.7.md)
  - [cmarkfind-indexer(7)](cmarkfind-indexer.7.md)
  - [cmarkfind-server(7)](cmarkfind-server.7.md)
  - [cmarkfind-indexer-delete(7)](cmarkfind-indexer-delete.7.md)
  - [cmarkfind-completion(7)](cmarkfind-completion.7.md)
  - [cmarkfind-query(7)](cmarkfind-query.7.md)
  - [cmarkfind-db(7)](cmarkfind-db.7.md)
  - [cmarkfind-exit-status(7)](cmarkfind-exit-status.7.md)
- [Change log](CHANGES.md)
- [About](about.md)
