package corpus

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// once is a context that is cancelled from the moment happened is true: a cancel
// that arrives just after the files of a download are in place.
type once struct{ happened func() bool }

func (once) Deadline() (time.Time, bool) { return time.Time{}, false }
func (once) Value(any) any               { return nil }
func (c once) Done() <-chan struct{} {
	if !c.happened() {
		return nil
	}
	d := make(chan struct{})
	close(d)
	return d
}
func (c once) Err() error {
	if c.happened() {
		return context.Canceled
	}
	return nil
}

// manifestIs is true once the manifest of dir is there and is not old.
func manifestIs(dir string, old []byte) func() bool {
	return func() bool {
		b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		return err == nil && !bytes.Equal(b, old)
	}
}

func TestACancelAfterTheFilesAreInPlaceStillRecordsTheSet(t *testing.T) {
	for _, source := range []string{"mirror", "reference"} {
		t.Run(source, func(t *testing.T) {
			p := newPublisher(t)
			db := filledDB(t)
			db.SetFetchOptions(quick())
			dir := db.SetIndexDir(extraName)
			if _, err := db.AddRemoteSet(once{manifestIs(dir, nil)}, extraName, source, p.manifest()); err != nil {
				t.Fatalf("add: %v", err)
			}
			if got, err := db.SetSource(context.Background(), extraName); err != nil || got != source {
				t.Fatalf("recorded as %q, %v", got, err)
			}
			old, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			p.serve(t, 2)
			if _, err := db.RefreshRemoteSet(once{manifestIs(dir, old)}, extraName); err != nil {
				t.Fatalf("refresh: %v", err)
			}
			var gen int
			if err := db.sql.QueryRow(`SELECT generation FROM sets WHERE site = ?`, extraName).Scan(&gen); err != nil || gen != 2 {
				t.Errorf("recorded generation %d, %v; the files are generation 2", gen, err)
			}
		})
	}
}
