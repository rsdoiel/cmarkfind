package remote

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/rsdoiel/cmarkfind/index"
	"github.com/rsdoiel/markdownweb/fetch"
)

/** Client reads published indexes through one fetcher, so that one pause per
 * host and one read of robots.txt serve everything a run asks of a site. A
 * program that answers many searches makes a run of each with Run.
 *
 * A published index is not subject to the Disallow lines of robots.txt. With
 * Options.Robots or Options.StrictRobots the host's Crawl-delay applies to it,
 * and one longer than a build waits refuses it. With Options.StrictRobots a 429
 * or 503, once the fetcher has waited out what it may, stops the Client from
 * asking that host anything more.
 *
 * Fields:
 *   Plan (func(manifestURL string, files int, pause time.Duration)) — when set,
 *     told how many files a Mirror is about to fetch and the least pause between them
 *   Progress (func(Progress)) — when set, told of each file a Mirror or MirrorAgain
 *     has had; called on the downloading goroutine, in order. Cancel with the context
 *
 * Example:
 *   c := remote.NewClient(fetch.Options{Pause: time.Second, Robots: true, StrictRobots: true})
 */
type Client struct {
	Plan     func(manifestURL string, files int, pause time.Duration)
	Progress func(Progress)

	opts fetch.Options
	f    *fetch.Fetcher

	mu        sync.Mutex // guards stopped and manifests
	stopped   map[string]error
	manifests map[string][]byte // read by a discovery, for what follows it

	saw func(*fetch.Result) // told of each answer for a file of a published index; for a survey
}

/** NewClient makes a Client.
 *
 * Parameters:
 *   opts (fetch.Options) — the fetcher's options; SameOrigin is always on
 *
 * Returns:
 *   *Client — no request has been made
 *
 * Example:
 *   c := remote.NewClient(fetch.Options{Pause: time.Second})
 */
func NewClient(opts fetch.Options) *Client {
	opts.SameOrigin = true
	return &Client{opts: opts, f: fetch.New(opts), stopped: map[string]error{}}
}

/** Run returns a Client for one run of a program that makes many, such as one
 * search of a service. It has read no robots.txt and has not been stopped, and
 * it shares c's pace: the pause is measured from the last request of either, and
 * a host is asked one request at a time by all of them.
 *
 * Returns:
 *   *Client — with c's options, Plan and Progress; no request has been made
 *
 * Example:
 *   ix, err := c.Run().OpenIndex(ctx, manifestURL)
 */
func (c *Client) Run() *Client {
	return &Client{Plan: c.Plan, Progress: c.Progress, opts: c.opts, f: c.f.NewRun(), stopped: map[string]error{}}
}

/** Fetcher returns the fetcher this Client's run asks with, for what else a
 * program asks of a site in the same run: it keeps the Client's pace, has read
 * the same robots.txt, and refuses a redirect to another origin. A stop the
 * Client noted from an answer is not the fetcher's: a program that was stopped
 * asks nothing more.
 *
 * Returns:
 *   *fetch.Fetcher — the run's own
 *
 * Example:
 *   run := c.Run()
 *   if _, err := run.Discover(ctx, site); !errors.Is(err, fetch.ErrStopped) {
 *       res, err := run.Fetcher().Get(ctx, site+".well-known/bonbon.json", "")
 *   }
 */
func (c *Client) Fetcher() *fetch.Fetcher { return c.f }

func (c *Client) maxDelay() time.Duration {
	if c.opts.MaxCrawlDelay != 0 {
		return c.opts.MaxCrawlDelay
	}
	return defaultMaxCrawlDelay
}

// admit says whether a file of a published index at href may be asked for, and
// waits out what the fetcher does not.
func (c *Client) admit(ctx context.Context, href string) error {
	u, err := url.Parse(href)
	if err != nil {
		return fmt.Errorf("%w: %q is not an address", index.ErrData, href)
	}
	c.mu.Lock()
	stop := c.stopped[u.Host]
	c.mu.Unlock()
	if stop != nil {
		return stop
	}
	if !c.opts.Robots && !c.opts.StrictRobots {
		return nil
	}
	r, err := c.f.Rules(ctx, href)
	if err != nil {
		return classify(err)
	}
	if r.CrawlDelay > c.maxDelay() {
		return fmt.Errorf("%w: %s asks for a Crawl-delay of %s, longer than a download waits", fetch.ErrForbidden, u.Host, r.CrawlDelay)
	}
	// with Robots off the fetcher leaves the Crawl-delay out, and a published
	// index keeps it all the same
	if !c.opts.Robots && r.CrawlDelay > c.opts.Pause {
		return c.sleep(ctx, r.CrawlDelay)
	}
	return nil
}

func (c *Client) sleep(ctx context.Context, d time.Duration) error {
	if c.opts.Sleep != nil {
		c.opts.Sleep(d)
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", fetch.ErrUnavailable, ctx.Err())
	}
}

// answered gives the error of an answer that ends the run for its host, nil for
// any other, and remembers it.
func (c *Client) answered(href string, res *fetch.Result, err error) error {
	if c.saw != nil {
		c.saw(res)
	}
	if !c.opts.StrictRobots {
		return nil
	}
	var stop error
	switch {
	case errors.Is(err, fetch.ErrStopped):
		stop = err
	case err == nil && (res.Status == 429 || res.Status == 503):
		stop = &fetch.StopError{URL: href, Status: res.Status}
	default:
		return nil
	}
	if u, perr := url.Parse(href); perr == nil {
		c.mu.Lock()
		c.stopped[u.Host] = stop
		c.mu.Unlock()
	}
	return stop
}

// pause is the least wait between requests to the host of href.
func (c *Client) pause(ctx context.Context, href string) time.Duration {
	d := c.opts.Pause
	if c.opts.Robots || c.opts.StrictRobots {
		if r, err := c.f.Rules(ctx, href); err == nil {
			d = max(d, r.CrawlDelay)
		}
	}
	return d
}

// source is NewSource through the Client.
func (c *Client) source(ctx context.Context, manifestURL string) (*Source, error) {
	u, err := url.Parse(manifestURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil ||
		path.Base(u.Path) != "manifest.json" {
		return nil, fmt.Errorf("%w: %q is not the address of a manifest.json", index.ErrData, manifestURL)
	}
	u.Path = strings.TrimSuffix(u.Path, "manifest.json")
	u.RawPath = ""
	return &Source{ctx: ctx, c: c, base: u}, nil
}

/** Discover is the function Discover through the Client.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the requests
 *   addr (string)         — a site address or a manifest address
 *
 * Returns:
 *   *Found — what was found
 *   error  — as Discover; fetch.ErrForbidden for too long a Crawl-delay; a *fetch.StopError for an answer that stops
 *
 * Example:
 *   f, err := c.Discover(ctx, "https://example.org/")
 */
func (c *Client) Discover(ctx context.Context, addr string) (*Found, error) {
	f, _, err := discover(ctx, reader{c: c}, addr)
	return f, err
}

/** OpenIndex is the function OpenIndex through the Client: the index is read at
 * the Client's pace, now and at each search, and a stop of the Client is one for
 * the index too. Nothing is stored.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the requests the index makes, now and at each search
 *   manifestURL (string)  — an http or https address ending in /manifest.json
 *
 * Returns:
 *   *index.Index — the index, to search
 *   error        — as OpenIndex, and as Client.Discover for a refusal or a stop
 *
 * Example:
 *   ix, err := c.OpenIndex(ctx, "https://example.org/cmarkfind/manifest.json")
 */
func (c *Client) OpenIndex(ctx context.Context, manifestURL string) (*index.Index, error) {
	ix, _, err := open(ctx, reader{c: c}, manifestURL, false)
	return ix, err
}

/** NewSource is the function NewSource through the Client. A program that
 * keeps an opened index for many searches gives it a source that reads from the
 * NewSource of each search's run: what the index has read is kept, and the rest
 * is asked for under that search's context.
 *
 * Parameters:
 *   ctx (context.Context) — cancels every request the Source makes
 *   manifestURL (string)  — an http or https address ending in /manifest.json
 *
 * Returns:
 *   *Source — the source; no request has been made
 *   error   — as NewSource
 *
 * Example:
 *   src, err := c.Run().NewSource(ctx, manifestURL)
 */
func (c *Client) NewSource(ctx context.Context, manifestURL string) (*Source, error) {
	return c.source(ctx, manifestURL)
}

/** NewReference is the function NewReference through the Client.
 *
 * Parameters:
 *   ctx (context.Context)  — cancels every request
 *   manifestURL (string)   — the address of the manifest.json the reference was made from
 *   dir (string)           — the folder StoreManifest wrote
 *
 * Returns:
 *   *Reference — an index.Source
 *   error      — as NewSource
 *
 * Example:
 *   src, err := c.NewReference(ctx, manifestURL, dir)
 */
func (c *Client) NewReference(ctx context.Context, manifestURL, dir string) (*Reference, error) {
	s, err := c.source(ctx, manifestURL)
	if err != nil {
		return nil, err
	}
	return &Reference{remote: s, dir: dir}, nil
}

/** StoreManifest is the function StoreManifest through the Client.
 *
 * Parameters:
 *   ctx (context.Context)  — cancels the request
 *   manifestURL (string)   — an http or https address ending in /manifest.json
 *   dir (string)           — the reference's folder, made when it is not there
 *
 * Returns:
 *   *Report — as StoreManifest
 *   error   — as StoreManifest, and as Client.Discover for a refusal or a stop
 *
 * Example:
 *   rep, err := c.StoreManifest(ctx, manifestURL, "idx/example")
 */
func (c *Client) StoreManifest(ctx context.Context, manifestURL, dir string) (*Report, error) {
	src, err := c.source(ctx, manifestURL)
	if err != nil {
		return nil, err
	}
	return storeManifest(src, manifestURL, dir, false)
}

/** Mirror is the function Mirror through the Client.
 *
 * Parameters:
 *   ctx (context.Context)  — cancels the requests
 *   manifestURL (string)   — an http or https address ending in /manifest.json
 *   dir (string)           — the mirror's folder
 *
 * Returns:
 *   *Report — as Mirror
 *   error   — as Mirror, and as Client.Discover for a refusal or a stop; the held copy is unchanged
 *
 * Example:
 *   rep, err := c.Mirror(ctx, manifestURL, "idx/example")
 */
func (c *Client) Mirror(ctx context.Context, manifestURL, dir string) (*Report, error) {
	src, err := c.source(ctx, manifestURL)
	if err != nil {
		return nil, err
	}
	return c.mirror(ctx, src, manifestURL, dir, false)
}
