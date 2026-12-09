// Package server is the loopback search service of cmarkfind (DR-0018): the
// handler that answers searches over a corpus, the OpenSearch description, and
// the settings of the configuration file. It binds 127.0.0.1 only, answers only requests
// made for the address it listens on, is read-only, and never builds an index.
package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rsdoiel/cmarkfind/corpus"
)

// ErrBadSetting marks a setting name or value the server does not accept (exit 2).
var ErrBadSetting = errors.New("server: bad setting")

/** Settings are the settings of the server, the server section of cmarkfind.yaml.
 *
 * Fields:
 *   Port (int)        — the port; 0 is a free one
 *   Address (string)  — the IP address to listen on; 127.0.0.1 (this machine only) unless set; 0.0.0.0 is every interface
 *   Hosts ([]string)  — Host names answered beside localhost and 127.0.0.1: a name or address answered with the listener's port, or NAME:PORT exactly
 *   Concurrency (int) — searches that may run at once
 *   Results (int)     — the most hits on a page, and the page size when none is asked for
 *   CSS (string)      — a stylesheet to link from the HTML pages; empty for none
 *   Info (bool)       — whether /version, /stats and /sets are answered
 *   Title (string)    — the service's name, in the description and wherever it names itself; empty is "cmarkfind"
 */
type Settings struct {
	Port        int
	Address     string
	Hosts       []string
	Concurrency int
	Results     int
	CSS         string
	Info        bool
	Title       string
}

// SettingNames is the settings, in the order show prints them.
var SettingNames = []string{"port", "address", "hosts", "concurrency", "results", "css", "info", "title"}

/** Version is what /version says.
 *
 * Fields:
 *   Name, Version, ReleaseDate, Hash (string) — the program's own, from version.go
 */
type Version struct{ Name, Version, ReleaseDate, Hash string }

/** Server is the handler of the service and its counters. Make one with New.
 *
 * Fields:
 *   BeforeSearch (func())          — a test seam, called after a search was admitted and before it runs
 *   ReadHeaderTimeout (time.Duration) — how long a client has to send its headers; zero is 5 s
 *   WriteTimeout (time.Duration)   — how long writing a response may take, not counting a search; zero is 60 s
 *   From (map[string]string)       — where a setting came from, for /stats: "file" or "command line"; a name left out is "default"
 *   Log (io.Writer)                — where warnings and internal errors go; nil is standard error
 */
type Server struct {
	BeforeSearch      func()
	ReadHeaderTimeout time.Duration
	WriteTimeout      time.Duration
	From              map[string]string
	Log               io.Writer

	db   *corpus.DB
	set  Settings
	ver  Version
	link string // the Link header of every response (item 6)

	port    atomic.Int64
	bound   atomic.Value // net.IP the listener is bound to; unspecified for every interface
	started time.Time
	sem     chan struct{} // searches that fetch nothing
	fetches chan struct{} // searches that have to fetch

	logMu                  sync.Mutex
	c2xx, c4xx, c5xx       atomic.Int64
	searches, busy, flight atomic.Int64
}

/** New makes the server for db with the given settings.
 *
 * Parameters:
 *   db (*corpus.DB)  — the corpus; it is only read
 *   s (Settings)     — the settings in force
 *   v (Version)      — what /version says
 *
 * Returns:
 *   *Server — the handler; give it a listener with Serve
 *
 * Example:
 *   srv := server.New(db, server.Defaults(), server.Version{Name: "cmarkfind", Version: "0.0.1"})
 */
func New(db *corpus.DB, s Settings, v Version) *Server {
	if s.Concurrency < 1 {
		s.Concurrency = 1
	}
	if s.Results < 1 {
		s.Results = 100
	}
	if s.Title == "" {
		s.Title = DefaultTitle
	}
	return &Server{db: db, set: s, ver: v, started: time.Now(), sem: make(chan struct{}, s.Concurrency), fetches: make(chan struct{}, fetchPlaces),
		link: `</opensearch.xml>; rel="search"; type="application/opensearchdescription+xml"; title="` + s.Title + `"`}
}

/** Listen binds 127.0.0.1 at port, and only that address.
 *
 * Parameters:
 *   port (int) — 0 to 65535; 0 takes a free port
 *
 * Returns:
 *   net.Listener — the listener
 *   error        — the system's (an address in use, a port refused)
 *
 * Example:
 *   ln, err := server.Listen(0)
 */
func Listen(port int) (net.Listener, error) { return ListenAddr("127.0.0.1", port) }

/** ListenAddr binds one IP address at port: 127.0.0.1 for this machine only,
 * an address of a network interface, or 0.0.0.0 (:: for IPv6) for all of them.
 * A name is not accepted: the address is the one bound, not one looked up.
 *
 * Parameters:
 *   addr (string) — an IPv4 or IPv6 address
 *   port (int)    — 0 to 65535; 0 takes a free port
 *
 * Returns:
 *   net.Listener — the listener
 *   error        — ErrBadSetting for something that is not an IP address; the system's otherwise (an address this machine does not have, a port in use or refused)
 *
 * Example:
 *   ln, err := server.ListenAddr("192.168.1.20", 8900)
 */
func ListenAddr(addr string, port int) (net.Listener, error) {
	ip := net.ParseIP(addr)
	if ip == nil || strings.Contains(addr, "%") {
		return nil, fmt.Errorf("%w: address: %q is not an IP address", ErrBadSetting, addr)
	}
	network := "tcp6"
	if ip.To4() != nil {
		network = "tcp4"
	}
	return net.Listen(network, net.JoinHostPort(ip.String(), strconv.Itoa(port)))
}

/** Serve answers requests on ln until ctx is done, then stops, giving requests
 * in progress a few seconds to finish.
 *
 * Parameters:
 *   ctx (context.Context) — cancelled to stop the server
 *   ln (net.Listener)     — from Listen
 *
 * Returns:
 *   error — nil after a clean stop; the listener's error otherwise
 *
 * Example:
 *   err := srv.Serve(ctx, ln)
 */
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if tcp, ok := ln.Addr().(*net.TCPAddr); ok {
		s.port.Store(int64(tcp.Port))
		s.bound.Store(tcp.IP)
	}
	rht := s.ReadHeaderTimeout
	if rht == 0 {
		rht = 5 * time.Second
	}
	hs := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: rht,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      s.writeTimeout(),
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	done := make(chan error, 1)
	go func() { done <- hs.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hs.Shutdown(shut)
	if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// logf writes one line to the log.
// fetchPlaces is how many searches that have to fetch a published index's files
// run at once, beside the Concurrency places of those that fetch nothing.
const fetchPlaces = 2

func (s *Server) writeTimeout() time.Duration {
	if s.WriteTimeout == 0 {
		return 60 * time.Second
	}
	return s.WriteTimeout
}

func (s *Server) logf(format string, a ...any) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	w := s.Log
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprintf(w, "cmarkfind: "+format+"\n", a...)
}

// statusRecorder notes the status a handler wrote, for the counters.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the connection's deadlines.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// Handler is the http.Handler: the checks every request passes, then the routes.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			if p := recover(); p != nil {
				s.logf("internal error: %v", p)
				if rec.status == 0 {
					fail(rec, http.StatusInternalServerError, "internal error")
				}
			}
			switch {
			case rec.status >= 500:
				s.c5xx.Add(1)
			case rec.status >= 400:
				s.c4xx.Add(1)
			case rec.status != 0:
				s.c2xx.Add(1)
			}
		}()
		s.serve(rec, r)
	})
}

// DefaultTitle is the service's name when the title setting is not given.
const DefaultTitle = "cmarkfind"

// setHeaders are on every response, errors included (item 9). The Link header
// names the OpenSearch description, so a client that asks for Markdown, which has
// no head to carry a <link>, still learns that search is here and where its
// description is (item 6). The target is relative: it is the description at the
// address the client already reached; its title is the title setting.
func (s *Server) setHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Link", s.link)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Vary", "Accept")
}

// fail answers with a status and one fixed line of plain text.
func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	fmt.Fprintln(w, msg)
}

// hostAllowed is true for localhost and 127.0.0.1 with the port the listener
// has, for the address the listener is bound to (when it is one address and not
// every interface), and for each name in the Hosts setting: with the listener's
// port, or exactly as listed when the entry has a port.
func (s *Server) hostAllowed(host string) bool {
	port := strconv.FormatInt(s.port.Load(), 10)
	host = strings.ToLower(host)
	if host == "localhost:"+port || host == "127.0.0.1:"+port {
		return true
	}
	if ip, ok := s.bound.Load().(net.IP); ok && !ip.IsUnspecified() && host == net.JoinHostPort(ip.String(), port) {
		return true
	}
	for _, h := range s.set.Hosts {
		if _, _, err := net.SplitHostPort(h); err == nil {
			if host == h {
				return true
			}
		} else if host == h+":"+port || host == "["+strings.Trim(h, "[]")+"]:"+port {
			return true
		}
	}
	return false
}

// serve is the checks of items 9 and 10, then the routes.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.setHeaders(w)
	if !s.hostAllowed(r.Host) {
		fail(w, http.StatusForbidden, "forbidden: not a request for this address")
		return
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "none" && site != "same-origin" {
		fail(w, http.StatusForbidden, "forbidden: a request made by another page")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		fail(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if len(r.RequestURI) > 8<<10 {
		fail(w, http.StatusRequestURITooLong, "request address too long")
		return
	}
	s.route(w, r)
}
