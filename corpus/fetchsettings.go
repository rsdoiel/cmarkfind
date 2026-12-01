package corpus

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// FetchSettingNames are the settings of how a web build behaves toward a site:
// robots (on or off) and user-agent.
var FetchSettingNames = []string{"robots", "user-agent"}

// ErrBadFetchSetting is a value or name a fetch setting refuses (exit 2).
var ErrBadFetchSetting = errors.New("bad setting")

const fetchPrefix = "fetch_"

/** FetchSettings are the politeness settings of a web build, kept in the
 * corpus file's meta table. A build reads them; it has no options for them.
 *
 * Fields:
 *   Robots (bool)      — obey robots.txt; default true
 *   UserAgent (string) — sent with each request; empty means the program's own
 */
type FetchSettings struct {
	Robots    bool
	UserAgent string
}

/** ReadFetchSettings reads the fetch settings, with the default for any that is
 * not stored.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the reads
 *
 * Returns:
 *   FetchSettings   — the settings in force
 *   map[string]bool — the names that are stored and not defaulted
 *   error           — from the database
 *
 * Example:
 *   s, stored, err := db.ReadFetchSettings(ctx)
 */
func (d *DB) ReadFetchSettings(ctx context.Context) (FetchSettings, map[string]bool, error) {
	s, stored := FetchSettings{Robots: true}, map[string]bool{}
	for _, name := range FetchSettingNames {
		v, ok, err := d.Meta(ctx, fetchPrefix+name)
		if err != nil {
			return s, nil, err
		}
		if !ok {
			continue
		}
		stored[name] = true
		if name == "robots" {
			s.Robots = v != "off"
		} else {
			s.UserAgent = v
		}
	}
	return s, stored, nil
}

/** WriteFetchSetting stores one fetch setting; the value "default" removes it.
 * Nothing is stored when the value is refused.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the write
 *   name (string)         — robots or user-agent
 *   value (string)        — on or off for robots; 1 to 200 printable characters for user-agent; or "default"
 *
 * Returns:
 *   error — ErrBadFetchSetting for an unknown name or a refused value; from the database
 *
 * Example:
 *   err := db.WriteFetchSetting(ctx, "robots", "off")
 */
func (d *DB) WriteFetchSetting(ctx context.Context, name, value string) error {
	switch name {
	case "robots", "user-agent":
	default:
		return fmt.Errorf("%w: %q is not a fetch setting (%s)", ErrBadFetchSetting, name, strings.Join(FetchSettingNames, ", "))
	}
	if value == "default" {
		return d.DeleteMeta(ctx, fetchPrefix+name)
	}
	bad := func(why string) error { return fmt.Errorf("%w: %s: %s", ErrBadFetchSetting, name, why) }
	if name == "robots" {
		if value != "on" && value != "off" {
			return bad(fmt.Sprintf("%q is not on or off", value))
		}
	} else {
		if value == "" || len(value) > 200 {
			return bad("not from 1 to 200 characters")
		}
		for _, r := range value {
			if r < 0x20 || r == 0x7f {
				return bad("has a control character")
			}
		}
	}
	return d.SetMeta(ctx, fetchPrefix+name, value)
}
