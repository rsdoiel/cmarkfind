package corpus

import (
	"os"
	"path/filepath"
	"runtime"
)

/** DefaultPath returns where the corpus lives when nothing names it:
 * cmarkfind/corpus.db in the user's data directory ($XDG_DATA_HOME or
 * ~/.local/share on Linux, ~/Library/Application Support on macOS,
 * %LocalAppData% on Windows). cmarkfind and cmarkbrowser both use it, so they
 * find the same file.
 *
 * Returns:
 *   string — the path
 *
 * Example:
 *   p := corpus.DefaultPath() // "/home/me/.local/share/cmarkfind/corpus.db"
 */
func DefaultPath() string {
	var base string
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if base = os.Getenv("LocalAppData"); base == "" {
			base = filepath.Join(home, "AppData", "Local")
		}
	case "darwin":
		base = filepath.Join(home, "Library", "Application Support")
	default:
		if base = os.Getenv("XDG_DATA_HOME"); base == "" {
			base = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(base, "cmarkfind", "corpus.db")
}

// LocalDirName is the folder a research workspace keeps its own index file and
// indexes in; Locate uses it when it is in the working directory.
const LocalDirName = ".cmarkfind"

/** Locate returns the index file to use and says why. The index file and the
 * indexes (the folder index/ beside it) live in one directory, and the first
 * of these names it: the -db file, the -dir directory, the CMARKFIND_DB
 * variable (a file), the CMARKFIND_DIR variable, a .cmarkfind directory in the
 * working directory (only that one, never a parent's, and only when it exists),
 * and cmarkfind/ in the user's data directory. Nothing is created.
 *
 * Parameters:
 *   dbFlag (string)  — the -db option, or ""
 *   dirFlag (string) — the -dir option, or ""
 *
 * Returns:
 *   string — the index file
 *   string — where it came from: -db, -dir, CMARKFIND_DB, CMARKFIND_DIR, ./.cmarkfind or default
 *
 * Example:
 *   p, why := corpus.Locate("", "") // "/home/me/.local/share/cmarkfind/corpus.db", "default"
 */
func Locate(dbFlag, dirFlag string) (string, string) {
	switch {
	case dbFlag != "":
		return dbFlag, "-db"
	case dirFlag != "":
		return filepath.Join(dirFlag, "corpus.db"), "-dir"
	}
	if p := os.Getenv("CMARKFIND_DB"); p != "" {
		return p, "CMARKFIND_DB"
	}
	if d := os.Getenv("CMARKFIND_DIR"); d != "" {
		return filepath.Join(d, "corpus.db"), "CMARKFIND_DIR"
	}
	if fi, err := os.Stat(LocalDirName); err == nil && fi.IsDir() {
		if abs, err := filepath.Abs(LocalDirName); err == nil {
			return filepath.Join(abs, "corpus.db"), "./" + LocalDirName
		}
	}
	return DefaultPath(), "default"
}

/** PathFromEnv returns the index file the environment and the working directory
 * name, as Locate says with no options: CMARKFIND_DB, CMARKFIND_DIR, a
 * .cmarkfind directory here, else DefaultPath.
 *
 * Returns:
 *   string — the path
 *
 * Example:
 *   p := corpus.PathFromEnv()
 */
func PathFromEnv() string {
	p, _ := Locate("", "")
	return p
}
