---
title: cmarkfind-init
section: 7
header: user manual
footer: version 0.0.4 9e49484
date: 2026-12-04
author: R. S. Doiel
---

# NAME

cmarkfind-init — write a starting configuration file

# SYNOPSIS

cmarkfind init [-json]

# DESCRIPTION

init writes a starting configuration file, cmarkfind.yaml, and prints its
path. The directory is the first of: the CMARKFIND_DIR variable (made when it
is not there), a .cmarkfind directory in the working directory, and cmarkfind
in the user's data directory. A file that is there is never changed: init says
so and exits 0. With -json the result is {"file": PATH, "written": BOOL}. init
takes no -db and no -dir.

The file names the index file (index_file), the directory of the indexes
(index_dir) and, under server, the service's settings. Paths are relative to
the file's directory; ~ and variables are not expanded. This version does not
read the file yet.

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
