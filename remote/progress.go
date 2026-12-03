package remote

/** Progress says how far a mirror has come: what a Client tells its Progress
 * field, once for each file of the index it has had.
 *
 * Fields:
 *   Manifest (string) — the manifest's address
 *   Name (string)     — the file just had, such as "w/<digest>.cbor.gz"
 *   Done (int)        — files of the index had so far, the manifest not counted; one taken from
 *                       the held copy or an unfinished download counts
 *   Total (int)       — files of the index besides the manifest; 0 while not yet known, which is
 *                       until the document tables are read. The last call has Done equal to Total
 *   Fetched (int)     — how many of Done came from the site
 *   Bytes (int64)     — read from the site so far, the manifest included
 *
 * Example:
 *   c.Progress = func(p remote.Progress) { fmt.Printf("%d of %d\n", p.Done, p.Total) }
 */
type Progress struct {
	Manifest string
	Name     string
	Done     int
	Total    int
	Fetched  int
	Bytes    int64
}
