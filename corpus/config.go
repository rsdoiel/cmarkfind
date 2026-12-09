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
	File     string // the configuration file, whether or not it is there
	CorpusDB string // the index file
	IndexDir string // the directory of the indexes
	Found    bool   // the file is there
	Server   map[string]string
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
		File:     filepath.Join(dir, ConfigName),
		CorpusDB: filepath.Join(dir, "corpus.db"),
		IndexDir: filepath.Join(dir, "index"),
		Server:   map[string]string{},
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
		case "corpus_db", "index_dir":
			p, ok := scalar(v)
			if !ok || p == "" {
				return fmt.Errorf("%s: not a path", key)
			}
			if !filepath.IsAbs(p) {
				p = filepath.Join(dir, p)
			}
			if key == "corpus_db" {
				c.CorpusDB = p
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
			return fmt.Errorf("%q is not a key (corpus_db, index_dir, server)", key)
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
