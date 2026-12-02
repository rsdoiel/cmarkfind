package remote

import (
	"context"
	"errors"
	"fmt"

	"github.com/rsdoiel/markdownweb/fetch"
)

// maxFailures is the failures in a row that end a run.
const maxFailures = 3

/** Failures follows the answers of one run against a site and says when to stop
 * asking: at once for a 429 or 503, and after 3 other failures in a row. A
 * success, a 404 or a 410 starts the count again. The zero value is ready.
 *
 * Example:
 *   var run remote.Failures
 *   res, err := f.Get(ctx, addr, "")
 *   if stop := run.Note(addr, res, err); stop != nil { return stop }
 */
type Failures struct{ inARow int }

/** Note records what came of one request.
 *
 * Parameters:
 *   href (string)         — the address asked
 *   res (*fetch.Result)   — the answer, nil with an error
 *   err (error)           — the fetcher's error
 *
 * Returns:
 *   error — nil to carry on; else matches fetch.ErrStopped and fetch.ErrUnavailable
 *
 * Example:
 *   stop := run.Note(addr, res, err)
 */
func (t *Failures) Note(href string, res *fetch.Result, err error) error {
	var cause error
	switch {
	case errors.Is(err, fetch.ErrStopped):
		return err
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded), errors.Is(err, fetch.ErrForbidden):
		return nil // the site said nothing
	case errors.Is(err, fetch.ErrUnavailable):
		cause = err
	case err != nil: // an answer that is wrong, such as a body too large, is an answer
		t.inARow = 0
		return nil
	case res.Status == 429 || res.Status == 503:
		return &fetch.StopError{URL: href, Status: res.Status}
	case res.Status >= 200 && res.Status < 300, res.Status == 304, res.Status == 404, res.Status == 410:
		t.inARow = 0
		return nil
	default:
		cause = fmt.Errorf("%s: HTTP status %d", href, res.Status)
	}
	return t.failed(cause)
}

// failed counts one failure.
func (t *Failures) failed(cause error) error {
	if t.inARow++; t.inARow < maxFailures {
		return nil
	}
	return fmt.Errorf("%w: %w: stopped after %d failures in a row, the last: %v", fetch.ErrStopped, fetch.ErrUnavailable, maxFailures, cause)
}
