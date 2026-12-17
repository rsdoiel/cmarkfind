
# Action Items

## Ideas to Explore

- [ ] cmarkfind should be able to leverage the cmarkbrowser's history and book files. 
- [ ] cmarkfind should be able to leverage knowledges bases configured in cmarkfind
- [ ] cmarkfind should use the verb, subverb DSL style we've established wth knowledge build's TUI providing both the scriptable actions but also a TUI to use it directly in a terminal. (The verb/subverb DSL exists; the TUI is GitHub issue #2.)
- [ ] If I am exploring something using cmarkfind, I should be able to add it to a designated knowledge base.
- [ ] The server should give HTML results the HTML links. When a client asks for `text/html` (the `.html` suffix, or an `Accept` that chooses HTML), each hit should link to the equivalent `.html` page and not the `.md` address, so one cmarkfind service answers the Markdown Web and the HTML Web for the sites built with antennaApp (it writes both `x.md` and `x.html`). Markdown and JSON keep the stored address. Needs a short record first (the rule: BonBon's `.md`/`.html` and `index`/folder pairing, markdownweb's `toc.Mirror.Translate` is the opposite direction; a fixed rule or a setting; what `index.md` becomes; keep `#fragment`; leave `collection://` and non-`.md` addresses; whether JSON offers both; a missing twin is a broken link). See the Phase 8 hand-off.

- [x] The partitioned static index is the search engine (Phase 4 done 2026-11-27). Still to explore: a site publishing its own index for cmarkfind and cmarkbrowser to read (Phase 5 index sets).

## Interactive Markdown web, after BonBon (exploration, 2026-12-17)

Notes: `agents/projects/bonbon/notes/interactive-markdown-web-exploration-20261217.md` in the Laboratory workspace.

- [ ] Build cmarkfind DR-0036 item 5: `cmarkfind server` serves `/.well-known/bonbon.json` (`urlSearch`) and `/.well-known/toc.opml`. Then try a search from an unmodified BonBon.
- [ ] Explore searching a CMarkFind server from any page in the BonBon fork (a personal search address in `config.json`). Decide after using the item above.
- [ ] Recheck DS-0001 and PL-0009 (the WASM search) against BonBon 0.6.64 before building: editing changed `index.js` and `main.js`.
- [ ] Explore how a changed site could tell cmarkfind to build it again (`urlUpdateSocket` or a feed). Not looked at.

## Someday, Maybe

- [ ] A web GUI to configure and manage a cmarkfind instance (sets, fill, curation, server settings).

## Modernization (2026-11-16)

To match the workspace standard (knowledge and opml are the models; Go 1.27.3 across repositories). Do one repository at a time; run the tests and `make -n release` after each step.

- [x] Makefile: add `generate`. Done 2026-11-26, from opml's Makefile.
- [x] Makefile: add `check-release` and make `release` run `generate` then `check-release`. Done 2026-11-26 (with `check-committed`); `make check-release` fails only on the uncommitted tree and the 0.0.0 release metadata.
- [x] Makefile: add `check-go-version`. Done 2026-11-26; codemeta.json now names `Go >= 1.27.4` and the markdownweb and go-sqlite requirements.
- [x] Drop the armv7l target and 32-bit Pi wording. Done 2026-11-26; the Makefile is opml's, with no armv7l target.
- [x] Add publish.bash and publish.ps1. Done 2026-11-26, from opml.
- [x] Add release.bash and release.ps1. Done 2026-11-26, from opml (the single-module script, not knowledge's nested-module one). Untried.
- [x] website.mak, page.tmpl, add-col-scope.lua, website.ps1: take knowledge's. Done 2026-11-26, from knowledge: PAGE_ORDER lists README, INSTALL, the two INSTALL_NOTES and about; toc.bash and css/site.css added; the dead User Manual nav link dropped (there is no user manual yet).

- [x] PROGRAMS = cmarkfind (2026-11-26, cmarkfind DR-0002 built). makefile_test.go and site_test.go added 2026-11-26 (from opml's; the website is built, with cmarkfind.1.md published from `make build`'s help output).
- [x] CLI follow-ups (DR-0002 Open): `fill -site-url`, `verbs`, `completion` built 2026-11-27. Open as its own item: completion of corpus values (pinned addresses, tags, sites).
- [x] Trickle: fill -batch/-every/-until-done built 2026-11-26 (cmarkfind DR-0004, proposed); schema version 3.
- [x] Curation: forget, exclude, unexclude built 2026-11-26 (cmarkfind DR-0003, proposed).
- [x] v0.0.1 release review 2026-11-26: go.mod on markdownweb v0.0.5, README/INSTALL/CHANGES.md brought current, codemeta.json 0.0.1. `help index` and nine per-topic section 7 pages added.
- [ ] Untried: `release.bash`, `publish.bash`, and the `.ps1` scripts; run `release.bash --dry-run` once the tree is committed.

## Embedding: progress and cancel (2026-12-03)

- [x] (built 2026-12-03) `remote.Client.Progress`: tell a program that embeds cmarkfind what a download has done, file by file (done, total, bytes, name). `Client.Plan` only gives the count once, before a mirror fetches. For cmarkbrowser; cmarkfind DR-0030 (proposed), for v0.0.4; build progress (issue #12) is designed separately.

- [x] (built 2026-12-03) `indexer delete NAME` removes, and says it removes, the `.partial` folder of a first download that failed or was cancelled. Found on the way: a set downloaded or referenced by its manifest address could not be deleted; fixed too.
- [x] (built 2026-12-03) `indexer delete -all` removes the unfinished downloads that belong to no index set, and says how many.

## GitHub

- [ ] issue #12 The output from `indexer build` need to be more verbose to indicate what the last request made was and the document counts for total estimated documents, documents indexed so far and documents remaining. The progress can be expressed as a progress bar.
- [ ] issue #8 The discover verb doesn't return the document count from sitemaps available at the URL provided
- [ ] issue #9 The discovery verb isn't identifying when a robots.txt is found or summarize the contraints required to remain polite
- [ ] issue #10 The HTTP headers often will indicate the frequency a user agent can make requests before the requests are refused, this should be in the discover stats if the response headers provide the information, other wise it should be indicate that this is not available from the response headers
- [ ] issue #11 The discovery results should also estimate the time to build the index
- [x] issue #1 command line completion
      Built 2026-11-27 (`completion` verb, Bash and PowerShell). Remaining: completion of corpus values (pinned addresses, tags, sites).
- [ ] issue #2 TUI needed
      The cmarkfind cli needs a TUI structured around its command line DSL similar to CL's clasm tool.
- [ ] issue #3 Indexing remote site issue.
      When I was unable to index https://dave.writersweb.org/scripting/ as a site.  No `./well-known/toc.opml` would found in discovery.
- [x] issue #4 Improve discovery results
      Built 2026-12-01: `discover SITE` reports the /.well-known/ files, the published index, sitemaps, the OpenSearch description, feeds and an estimate of the document count with its source.
      There are several methods of discovering pages to be indexed on the Markdown Web

          - `./well-known/toc.opml` lists page URLs
          - sitemaps
          - RSS feeds

      (2026-11-30: the `discover` verb must also report the `/.well-known/` files, sitemap, OpenSearch description, feeds, and an estimate of the document count (from toc.opml, the sitemap or feeds), so the right build strategy can be chosen.)
      The discovery results should indicate if any of these are available. If they are then a crawl can be kicked off using a specific one. A traditional crawl should be possible too, but that option should be the last resort and probably not integrated into the browsers (unknown time and network costs). 
- [x] issue #5 Add support to designate a URL to listen on. This could be done as an optional parametere following `cmarkfind server` and also designated in the cmarkfind's YAML configuration file.
      Built 2026-12-09: `address` and `hosts` under `server:` in `cmarkfind.yaml`; default unchanged (127.0.0.1); a Host name without a port is answered with the listener's port, NAME:PORT exactly; `info` defaults off for a non-loopback address unless the file says on; an address that cannot be bound is exit 73 (77 for a refused port); X-Forwarded-Host and -Proto are read from a local proxy for /opensearch.xml. Not built: a one-off command-line address (`server port N` is the only one-off).
      Added 2026-12-09, from setting cmarkfind up as a service on harvey: today `server` listens on 127.0.0.1 only, on a port (`server port N`, the `port` setting), and answers only a `Host` of `localhost` or `127.0.0.1` with that port (cmarkfind-server(7)). Add an address setting beside `port` (and a way to give it on the command line) so a service can listen on a LAN address or 0.0.0.0. That drops two of the server's stated guarantees ("this machine and no other"), so it needs a short decision record first: what the default stays (127.0.0.1); a setting that lists the `Host` names the server answers to (harvey.local, harvey.lan, an address), since the Host check is what a browser or proxy on another machine would hit; whether `info` (`/sets` names folders) should then default to off for a non-loopback address; the exit status for an address that cannot be bound (73 or 77 as now). No login and no TLS stay as they are; say so in the help.
- [x] issue #13 Locate the index file, the indexes and the configuration on another file system (a mounted USB drive on harvey) by an override, not by the user data directory
      Built 2026-12-09 as a configuration file, not an option: `cmarkfind.yaml` names the index file, the index directory and the server settings; `CMARKFIND_DIR`, else `./.cmarkfind`, else the user data directory; `cmarkfind init` writes it. `-db`, `CMARKFIND_DB` and `CMARKFIND_INDEX` are removed. Not built: `list` does not say which configuration it used; no check that the index file is on a local file system (documented only).
      Added 2026-12-09. The pieces exist: `-db FILE` or `CMARKFIND_DB` names the index file, `CMARKFIND_INDEX` the index folder (default: beside the index file), and the server settings live in the index file, so they follow it. What is missing is one thing to point at: a service has to set two variables and keep them paired (exit 78 when an index folder belongs to another index file). Add a **directory** override, `-dir DIR` on the command line and `CMARKFIND_DIR` in the environment, that holds `corpus.db` and `index/` (and any future configuration), so a systemd unit names one directory. Order, first wins: `-db` and `-index` for their own file, then `CMARKFIND_DB` and `CMARKFIND_INDEX`, then `-dir`, then `CMARKFIND_DIR`, then the default (`cmarkfind/` in the user data directory). Open, to settle before building: (1) whether "local directory" also means a `.cmarkfind/` (or similar) found in the working directory without being told, which is convenient and surprising for a service started from `/`; recommended: explicit only; (2) the names (`-dir`, `CMARKFIND_DIR`); (3) whether the directory is created when it is missing (`indexer build` yes, `server` and `search` no, as now: exit 66); (4) the help, `list` and `server show` say which directory they are using and why. Needs tests for each step of the order, and a check that the SQLite index file is on a local file system (WAL locking is unreliable on NFS or SMB; at least document it).
      Related: the systemd unit and timer examples for harvey (service, nightly `indexer build`, `RequiresMountsFor=`), which belong in INSTALL.md or a docs page once this is built, and the wsfn issues about proxying `/search` (path not stripped, Host rewritten) filed 2026-12-09.
- [ ] issue #6 If the content indexes is available as HTML then the HTML link should be used when the list is returned as HTML
- [ ] issue #7 Review and track Scripts' reference docs on BonBon
      BonBon is a bit of a moving target. There's been revisions to some behaviors recently with feed back from the BonBon community.

      On each release of cmarkfind we need to double check against the BonBon web reference at https://raw.githubusercontent.com/scripting/BonBon/main/docs/readme.md
