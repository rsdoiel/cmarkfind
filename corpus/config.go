package corpus

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConfigName is the configuration file's name in the configuration directory.
const ConfigName = "cmarkfind.yaml"

// maxConfig is the most bytes a configuration file holds.
const maxConfig = 64 * 1024

// ErrConfig reports a configuration file that cannot be used.
var ErrConfig = errors.New("bad configuration")

/** Config is what cmarkfind.yaml says, with the built-in default for every
 * path it leaves out. Server holds the keys of its server section as text, a
 * list joined by commas; package server checks them.
 */
type Config struct {
	File      string // the configuration file, whether or not it is there
	IndexFile string // the index file
	IndexDir  string // the directory of the indexes
	Found     bool   // the file is there
	From      string // why that directory, as ConfigDir says it; "" from ReadConfig
	Server    map[string]string
}

// ErrNoConfig reports a configuration directory that was asked for, by
// CMARKFIND_DIR or by being there as .cmarkfind, and has no cmarkfind.yaml. It
// is fs.ErrNotExist too.
var ErrNoConfig error = noConfig{}

type noConfig struct{}

func (noConfig) Error() string        { return "no configuration file" }
func (noConfig) Is(target error) bool { return target == fs.ErrNotExist }

/** LoadConfig returns the configuration in force: cmarkfind.yaml in ConfigDir.
 * It is how cmarkfind and a program that shares its index sets find them. In
 * the default directory a missing file means the defaults; anywhere else it is
 * an error, so that a mistyped CMARKFIND_DIR makes no empty index. Nothing is
 * created.
 *
 * Returns:
 *   Config — the configuration, From saying why that directory
 *   error  — ErrNoConfig, ErrConfig, or from reading the file
 *
 * Example:
 *   c, err := corpus.LoadConfig()
 *   if err == nil { db, err = corpus.OpenConfig(c) }
 */
func LoadConfig() (Config, error) {
	dir, from := ConfigDir()
	c, err := ReadConfig(dir)
	c.From = from
	if err == nil && !c.Found && from != "default" {
		err = fmt.Errorf("%w: %s is not there (the directory is from %s); cmarkfind init writes it", ErrNoConfig, c.File, from)
	}
	return c, err
}

/** OpenConfig opens the index file a configuration names, as Open does, keeping
 * its indexes in the configuration's index directory.
 *
 * Parameters:
 *   c (Config) — the configuration, as LoadConfig returns it
 *
 * Returns:
 *   *DB   — the index file
 *   error — as Open
 *
 * Example:
 *   db, err := corpus.OpenConfig(c)
 */
func OpenConfig(c Config) (*DB, error) {
	db, err := Open(c.IndexFile)
	if err != nil {
		return nil, err
	}
	db.indexDir = c.IndexDir
	return db, nil
}

/** ConfigDir returns the configuration directory and says why: the
 * CMARKFIND_DIR variable, else a .cmarkfind directory in the working directory
 * (only that one, never a parent's), else cmarkfind/ in the user's data
 * directory. Nothing is created.
 *
 * Returns:
 *   string — the directory
 *   string — CMARKFIND_DIR, ./.cmarkfind or default
 *
 * Example:
 *   dir, why := corpus.ConfigDir() // "/home/me/.local/share/cmarkfind", "default"
 */
func ConfigDir() (string, string) {
	if d := os.Getenv("CMARKFIND_DIR"); d != "" {
		if abs, err := filepath.Abs(d); err == nil {
			d = abs
		}
		return d, "CMARKFIND_DIR"
	}
	if fi, err := os.Stat(LocalDirName); err == nil && fi.IsDir() {
		if abs, err := filepath.Abs(LocalDirName); err == nil {
			return abs, "./" + LocalDirName
		}
	}
	return filepath.Dir(DefaultPath()), "default"
}

/** ReadConfig reads cmarkfind.yaml in a directory. A missing file is not an
 * error: the result has the defaults and Found false. Paths are relative to the
 * directory and taken as written: no ~ and no variable is expanded.
 *
 * Parameters:
 *   dir (string) — the configuration directory
 *
 * Returns:
 *   Config — the configuration
 *   error  — ErrConfig for a file that cannot be used, naming it and the key; from reading it
 *
 * Example:
 *   c, err := corpus.ReadConfig(dir)
 */
func ReadConfig(dir string) (Config, error) {
	c := Config{
		File:      filepath.Join(dir, ConfigName),
		IndexFile: filepath.Join(dir, "index.db"),
		IndexDir:  filepath.Join(dir, "index"),
		Server:    map[string]string{},
	}
	f, err := os.Open(c.File)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxConfig+1))
	if err != nil {
		return c, err
	}
	c.Found = true
	bad := func(format string, a ...any) (Config, error) {
		return c, fmt.Errorf("%w: %s: %s", ErrConfig, c.File, fmt.Sprintf(format, a...))
	}
	if len(data) > maxConfig {
		return bad("over %d bytes", maxConfig)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc, more yaml.Node
	switch err := dec.Decode(&doc); {
	case err == io.EOF:
		return c, nil
	case err != nil:
		return bad("%v", err)
	}
	if err := dec.Decode(&more); err != io.EOF {
		return bad("more than one YAML document")
	}
	root := doc.Content[0]
	if isNull(root) {
		return c, nil
	}
	err = eachKey(root, "", func(key string, v *yaml.Node) error {
		switch key {
		case "index_file", "index_dir":
			p, ok := scalar(v)
			if !ok || p == "" {
				return fmt.Errorf("%s: not a path", key)
			}
			if !filepath.IsAbs(p) {
				p = filepath.Join(dir, p)
			}
			if key == "index_file" {
				c.IndexFile = p
			} else {
				c.IndexDir = p
			}
		case "server":
			if isNull(v) {
				return nil
			}
			return eachKey(v, "server.", func(name string, v *yaml.Node) error {
				text, ok := scalar(v)
				if v.Kind == yaml.SequenceNode && name == "hosts" {
					var items []string
					ok = true
					for _, n := range v.Content {
						s, isText := scalar(n)
						ok = ok && isText && !strings.Contains(s, ",")
						items = append(items, s)
					}
					text = strings.Join(items, ",")
				}
				if !ok {
					return fmt.Errorf("server.%s: not a value", name)
				}
				c.Server[name] = text
				return nil
			})
		default:
			return fmt.Errorf("%q is not a key (index_file, index_dir, server)", key)
		}
		return nil
	})
	if err != nil {
		return bad("%v", err)
	}
	return c, nil
}

// isNull reports a value left empty.
func isNull(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

// scalar is the text of a single value that is there.
func scalar(n *yaml.Node) (string, bool) {
	if n.Kind != yaml.ScalarNode || isNull(n) {
		return "", false
	}
	return n.Value, true
}

// eachKey calls fn for every key of a mapping, refusing a key given twice.
// prefix names the mapping in an error.
func eachKey(n *yaml.Node, prefix string, fn func(string, *yaml.Node) error) error {
	if n.Kind != yaml.MappingNode {
		name := strings.TrimSuffix(prefix, ".")
		if name == "" {
			name = "the file"
		}
		return fmt.Errorf("%s: not a list of keys and values", name)
	}
	seen := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key := n.Content[i].Value
		if seen[key] {
			return fmt.Errorf("%s%s: given twice", prefix, key)
		}
		seen[key] = true
		if err := fn(key, n.Content[i+1]); err != nil {
			return err
		}
	}
	return nil
}

// configTemplate is the file init writes. info stays a comment so that it keeps
// following the address, and concurrency so that it follows the machine.
const configTemplate = `# cmarkfind configuration. Paths are relative to this file's directory and are
# taken as written: ~ and $NAME are not expanded. A key left out or commented
# has its default. See cmarkfind-server(7).
index_file: index.db   # the index file
index_dir: index       # the indexes
server:
  address: 127.0.0.1   # one IP address; 0.0.0.0 or "::" opens it to the network
  hosts: []            # other host names to answer, e.g. [harvey.local]
  port: 8900
  # info: on           # /version, /stats, /sets; off beyond this machine unless on
  # title: cmarkfind   # up to 16 characters
  # results: 100       # most hits on a page
  # concurrency: 4     # searches at once; default the number of CPUs, at least 2
  # css: /style.css    # a stylesheet for the HTML pages
`

/** WriteConfig writes a starting cmarkfind.yaml in a directory, making the
 * directory when it is not there. A file that is there is left as it is.
 *
 * Parameters:
 *   dir (string) — the configuration directory
 *
 * Returns:
 *   string — the file
 *   bool   — it was written
 *   error  — the directory or the file cannot be made
 *
 * Example:
 *   path, written, err := corpus.WriteConfig(dir)
 */
func WriteConfig(dir string) (string, bool, error) {
	p := filepath.Join(dir, ConfigName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return p, false, err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		fi, serr := os.Stat(p)
		if serr != nil {
			return p, false, serr
		}
		if !fi.Mode().IsRegular() {
			return p, false, fmt.Errorf("%s is there and is not a file", p)
		}
		return p, false, nil
	}
	if err != nil {
		return p, false, err
	}
	_, err = f.WriteString(configTemplate)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(p) // never leave half a file
		return p, false, err
	}
	return p, true, nil
}
