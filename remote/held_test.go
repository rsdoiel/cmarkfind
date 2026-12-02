package remote_test

import "github.com/rsdoiel/cmarkfind/index"

func heldAt(dir string) (uint64, error) {
	ix, err := index.Open(dir)
	if err != nil {
		return 0, err
	}
	return ix.Generation(), nil
}
