package server

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"
)

var whole = regexp.MustCompile(`^[0-9]{1,9}$`)

/** Defaults are the settings of a server nobody has configured: port 8900, as
 * many searches at once as there are CPUs (at least 2), 100 hits a page, no
 * stylesheet and the information endpoints on.
 *
 * Returns:
 *   Settings — the defaults
 *
 * Example:
 *   s := server.Defaults()
 */
func Defaults() Settings {
	return Settings{Port: 8900, Address: "127.0.0.1", Concurrency: max(2, runtime.NumCPU()), Results: 100, Info: true, Title: DefaultTitle}
}

// infoDefault turns info off for an address beyond this machine, which would
// otherwise list /sets, and so folders, until someone turns it on.
func infoDefault(s *Settings, given map[string]bool) {
	if ip := net.ParseIP(s.Address); !given["info"] && ip != nil && !ip.IsLoopback() {
		s.Info = false
	}
}

// apply puts a checked value into the settings.
func apply(s *Settings, name, v string) {
	switch name {
	case "port":
		s.Port, _ = strconv.Atoi(v)
	case "address":
		s.Address = v
	case "hosts":
		s.Hosts = nil
		if v != "" {
			s.Hosts = strings.Split(v, ",")
		}
	case "concurrency":
		s.Concurrency, _ = strconv.Atoi(v)
	case "results":
		s.Results, _ = strconv.Atoi(v)
	case "css":
		s.CSS = v
	case "info":
		s.Info = v == "on"
	case "title":
		s.Title = v
	}
}

// checkSetting validates a value and returns it in its normal form.
func checkSetting(name, v string) (string, error) {
	bad := func(format string, a ...any) (string, error) {
		return "", fmt.Errorf("%w: %s: %s", ErrBadSetting, name, fmt.Sprintf(format, a...))
	}
	ranged := func(lo, hi int) (string, error) {
		if !whole.MatchString(v) {
			return bad("%q is not a whole number from %d to %d", v, lo, hi)
		}
		n, _ := strconv.Atoi(v)
		if n < lo || n > hi {
			return bad("%d is not from %d to %d", n, lo, hi)
		}
		return strconv.Itoa(n), nil
	}
	switch name {
	case "port":
		return ranged(0, 65535)
	case "address":
		ip := net.ParseIP(v)
		if ip == nil || strings.Contains(v, "%") {
			return bad("%q is not an IPv4 or IPv6 address (a name is not accepted)", v)
		}
		return ip.String(), nil
	case "hosts":
		return checkHosts(v)
	case "concurrency":
		return ranged(1, 256)
	case "results":
		return ranged(1, 1000)
	case "info":
		if v != "on" && v != "off" {
			return bad("%q is not on or off", v)
		}
		return v, nil
	case "css":
		if v == "" {
			return "", nil
		}
		return checkCSS(v)
	case "title":
		return checkTitle(v)
	}
	return bad("not a setting")
}

// checkCSS accepts an http or https address, or a path that starts with one /.
func checkCSS(v string) (string, error) {
	bad := func(why string) (string, error) {
		return "", fmt.Errorf("%w: css: %q is %s", ErrBadSetting, v, why)
	}
	if len(v) > 2048 {
		return bad("over 2,048 bytes")
	}
	for _, r := range v {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("\"'<>\\`", r) {
			return bad("not a plain address or path")
		}
	}
	if strings.HasPrefix(v, "/") {
		if strings.HasPrefix(v, "//") {
			return bad("a network-path reference, not a path or an http or https address")
		}
		return v, nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return bad("not a path starting with / or an http or https address")
	}
	return v, nil
}

// cssOrigin is what the content security policy allows for styles: 'self' for a
// path, the stylesheet's scheme and host for an address, empty for none.
func cssOrigin(css string) string {
	switch {
	case css == "":
		return ""
	case strings.HasPrefix(css, "/"):
		return "'self'"
	}
	u, _ := url.Parse(css)
	return u.Scheme + "://" + u.Host
}

// checkTitle accepts 1 to 16 characters of printable ASCII, without a quote, an
// apostrophe, a backslash, an angle bracket or an ampersand, and with no space at
// either end. 16 is OpenSearch's limit for a ShortName; the rest keeps the name
// the same in an XML attribute, an HTML page, a Markdown heading and the quoted
// title of a Link header.
func checkTitle(v string) (string, error) {
	bad := func(why string) (string, error) {
		return "", fmt.Errorf("%w: title: %q is %s", ErrBadSetting, v, why)
	}
	if v == "" || len(v) > 16 {
		return bad("not from 1 to 16 characters")
	}
	if v != strings.TrimSpace(v) {
		return bad("spaced at an end")
	}
	for _, r := range v {
		if r < 0x20 || r > 0x7e || strings.ContainsRune("\"'\\<>&", r) {
			return bad("not plain printable ASCII without \" ' \\ < > or &")
		}
	}
	return v, nil
}

// maxHosts is the most names the hosts setting holds.
const maxHosts = 16

// checkHosts accepts up to 16 comma separated host names or IP addresses, each
// with an optional port, and returns them lower case, trimmed and joined by
// commas; an empty list is allowed. A name has letters, digits, dots and hyphens
// only, so it cannot carry a path, a credential or markup.
func checkHosts(v string) (string, error) {
	bad := func(why string) (string, error) {
		return "", fmt.Errorf("%w: hosts: %q is %s", ErrBadSetting, v, why)
	}
	if strings.TrimSpace(v) == "" {
		return "", nil
	}
	parts := strings.Split(v, ",")
	if len(parts) > maxHosts {
		return bad(fmt.Sprintf("more than %d names", maxHosts))
	}
	for i, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if !hostName.MatchString(p) {
			return bad("not a list of host names or addresses, each with an optional :PORT")
		}
		if _, port, ok := strings.Cut(p[strings.LastIndex(p, "]")+1:], ":"); ok {
			if n, _ := strconv.Atoi(port); n < 1 || n > 65535 {
				return bad("a port outside 1 to 65535")
			}
		}
		parts[i] = p
	}
	return strings.Join(parts, ","), nil
}
