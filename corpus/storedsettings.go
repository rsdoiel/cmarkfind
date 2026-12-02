package corpus

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"net/url"
	"os"
)

/** ReadStoredFetchSettings reads the fetch settings of an index file without
 * opening it for use: it never creates, upgrades or writes the file, for a
 * program that only asks a site what it offers. Open would upgrade an older
 * file, which can delete what it holds.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the reads
 *   path (string)         — the index file
 *
 * Returns:
 *   FetchSettings   — the settings in force; the defaults with no file, and with an error
 *   map[string]bool — the names that are stored and not defaulted
 *   error           — a file that is there and cannot be read as an index file
 *
 * Example:
 *   s, _, err := corpus.ReadStoredFetchSettings(ctx, "index.db")
 */
func ReadStoredFetchSettings(ctx context.Context, path string) (FetchSettings, map[string]bool, error) {
	defaults := FetchSettings{Robots: true}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return defaults, map[string]bool{}, nil
		}
		return defaults, nil, err
	}
	// A read-only connection to a file in write-ahead mode makes the log's side
	// files when they are not there. With no log nothing is outside the file, so
	// it is read as one that cannot change, which makes nothing.
	mode := "mode=ro&_pragma=busy_timeout(5000)"
	if _, err := os.Stat(path + "-wal"); errors.Is(err, fs.ErrNotExist) {
		mode = "mode=ro&immutable=1"
	}
	raw, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+mode)
	if err != nil {
		return defaults, nil, classify(err)
	}
	defer raw.Close()
	s, stored, err := (&DB{sql: raw, path: path}).ReadFetchSettings(ctx)
	if err != nil {
		return defaults, nil, err
	}
	return s, stored, nil
}
