//go:build !race

package index

// bombLimit is what a refused bomb may make the reader allocate.
const bombLimit = 40 << 20
