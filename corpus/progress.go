package corpus

import "github.com/rsdoiel/markdownweb/fetch"

// The phases of a web build, as BuildProgress.Phase gives them.
const (
	PhaseOutline  = "outline"  // reading the table of contents and what it includes
	PhasePages    = "pages"    // asking for the listed pages
	PhaseIndexing = "indexing" // writing the index
)

/** BuildProgress says how far a web build has come (cmarkfind DR-0032).
 *
 * Fields:
 *   Phase (string)    — PhaseOutline, PhasePages or PhaseIndexing
 *   Address (string)  — the last request made
 *   Status (int)      — its answer, 0 when there was none
 *   Done (int)        — listed pages dealt with, whatever came of them
 *   Total (int)       — listed pages; 0 while not yet known, which is until the outline walk ends
 *   Read (int)        — pages of Done read as Markdown; none is in the index until the build ends
 *   Missing (int)     — answered 404 or 410
 *   Failed (int)      — could not be fetched or parsed
 *   Forbidden (int)   — robots.txt keeps out; no request was made for them
 *   Skipped (int)     — answered but are not Markdown
 *
 * Example:
 *   db.SetBuildProgress(func(p corpus.BuildProgress) { fmt.Println(p.Done, "of", p.Total) })
 */
type BuildProgress struct {
	Phase   string
	Address string
	Status  int

	Done, Total int

	Read, Missing, Failed, Forbidden, Skipped int
}

/** SetBuildProgress sets what a web build (FillRemote) tells how far it has
 * come: after each request for an outline, once when the outline walk ends (the
 * first call with a Total), after each listed page, and once before the index
 * is written, when it is. It is called on the building goroutine, in order. A
 * build that is stopped or cancelled makes no further call. Builds of folders
 * say nothing. Set it before the DB is used from more than one goroutine.
 *
 * Parameters:
 *   f (func(BuildProgress)) — what to tell, nil (the default) for nothing; a
 *                             program that wants the build ended cancels its context
 *
 * Example:
 *   db.SetBuildProgress(func(p corpus.BuildProgress) { count <- p.Done })
 */
func (d *DB) SetBuildProgress(f func(BuildProgress)) { d.progress = f }

// follower keeps the counts of one web build and passes them on.
type follower struct {
	tell func(BuildProgress)
	p    BuildProgress
}

func (f *follower) say() {
	if f.tell != nil {
		f.tell(f.p)
	}
}

// asked records a request and its answer, nil when there was none.
func (f *follower) asked(addr string, res *fetch.Result) {
	f.p.Address, f.p.Status = addr, 0
	if res != nil {
		f.p.Status = res.Status
	}
}
