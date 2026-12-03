//go:build race

package index

// bombLimit is what a refused bomb may make the reader allocate; the race
// detector adds to it.
const bombLimit = 48 << 20
