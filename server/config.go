package server

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rsdoiel/cmarkfind/corpus"
)

/** ConfigSettings returns the server settings a configuration file gives, with
 * the default for any it leaves out. info is on, off, true or false, and when it
 * is left out it is off for an address beyond this machine.
 *
 * Parameters:
 *   c (corpus.Config) — the configuration, as corpus.ReadConfig returns it
 *
 * Returns:
 *   Settings        — the settings in force
 *   map[string]bool — the names the file gives
 *   error           — corpus.ErrConfig for an unknown key or a refused value, naming the file and the key
 *
 * Example:
 *   s, given, err := server.ConfigSettings(c)
 */
func ConfigSettings(c corpus.Config) (Settings, map[string]bool, error) {
	s, given := Defaults(), map[string]bool{}
	names := make([]string, 0, len(c.Server))
	for name := range c.Server {
		names = append(names, name)
	}
	slices.Sort(names) // the same error for the same file
	for _, name := range names {
		if !slices.Contains(SettingNames, name) {
			return Defaults(), nil, fmt.Errorf("%w: %s: server.%s is not a key (%s)", corpus.ErrConfig, c.File, name, strings.Join(SettingNames, ", "))
		}
		v := c.Server[name]
		if name == "info" {
			switch strings.ToLower(v) {
			case "true":
				v = "on"
			case "false":
				v = "off"
			}
		}
		norm, err := checkSetting(name, v)
		if err != nil {
			// not %w of err: ErrBadSetting is a mistake on the command line (exit 2)
			return Defaults(), nil, fmt.Errorf("%w: %s: server.%s", corpus.ErrConfig, c.File, strings.TrimPrefix(err.Error(), ErrBadSetting.Error()+": "))
		}
		apply(&s, name, norm)
		given[name] = true
	}
	infoDefault(&s, given)
	return s, given, nil
}
