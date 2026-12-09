package corpus

import (
	"os"
	"path/filepath"
	"runtime"
)

/** DefaultPath returns the index file of the default configuration directory:
 * cmarkfind/index.db in the user's data directory ($XDG_DATA_HOME or
 * ~/.local/share on Linux, ~/Library/Application Support on macOS,
 * %LocalAppData% on Windows). cmarkfind and cmarkbrowser both use it, so they
 * find the same file.
 *
 * Returns:
 *   string — the path
 *
 * Example:
 *   p := corpus.DefaultPath() // "/home/me/.local/share/cmarkfind/index.db"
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
	return filepath.Join(base, "cmarkfind", "index.db")
}

// LocalDirName is the folder a research workspace keeps its own configuration
// in; ConfigDir uses it when it is in the working directory.
const LocalDirName = ".cmarkfind"
