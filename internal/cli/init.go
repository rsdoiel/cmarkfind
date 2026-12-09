package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// writeConfig writes the starting configuration file in dir; a failure other
// than a refused permission is exit 73.
func writeConfig(dir string) (string, bool, error) {
	p, written, err := corpus.WriteConfig(dir)
	if err != nil && !errors.Is(err, fs.ErrPermission) {
		err = fmt.Errorf("%w: %v", ErrCantCreate, err)
	}
	return p, written, err
}

// initVerb is cmarkfind init.
func (o *out) initVerb(_ context.Context, _ string, args []string) error {
	fset, j := flags("init", o)
	if err := parse(fset, args, o, j); err != nil {
		return err
	}
	if fset.NArg() != 0 {
		return fmt.Errorf("%w: init takes no argument; CMARKFIND_DIR names another directory", ErrUsage)
	}
	if o.fileFrom == "-db" || o.fileFrom == "-dir" {
		return fmt.Errorf("%w: init does not take %s; CMARKFIND_DIR names another directory", ErrUsage, o.fileFrom)
	}
	dir, _ := corpus.ConfigDir()
	p, written, err := writeConfig(dir)
	if err != nil {
		return err
	}
	switch {
	case o.json:
		b, err := json.Marshal(map[string]any{"file": p, "written": written})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(o.stdout, "%s\n", b)
		return err
	case written:
		_, err = fmt.Fprintf(o.stdout, "wrote %s\n", p)
	default:
		_, err = fmt.Fprintf(o.stdout, "%s is already there, left as it is\n", p)
	}
	return err
}
