package cli

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/rsdoiel/cmarkfind"
)

// The tests of cmarkfind PL-0005, slice 1: the help page and every topic page
// use the words of DR-0021 to DR-0023 and describe no feature that is gone
// (stored pages, exclude, batches, tags, pins, fill, forget, stats, the
// library). CHANGES.md keeps the old words as history; the help does not.

// retired matches a retired word, whole word, any case.
var retired = regexp.MustCompile(`(?i)(^|[^a-z-])(fill|fills|filled|filling|forget|forgets|library|libraries|stats|exclude|unexclude|excluded|exclusion|exclusions|pin|pins|pinned|unpin|untag|corpus|batch|-batch|-every|etag|-site-url|-robots|-user-agent|-no-corpus|-corpus)([^a-z-]|$)`)

// kept lists lines that may hold a retired word, each with its reason. A line
// matches when it contains the text.
var kept = []struct{ text, why string }{
	{"cmarkfind/corpus.db", "the default file name, which the program still uses"},
	{"corpus_db", "the configuration file's key, as cmarkfind.yaml spells it"},
	{"(corpus.db)", "the file name inside a -dir folder"},
	{"(DIR/corpus.db)", "the file name inside a -dir folder"},
	{"/stats says", "the server's address /stats"},
	{"exclude a bound", "a range bound in the query syntax"},
	{"exclude it", "a range bound in the query syntax"},
	{"excluded year", "a range bound in the query syntax"},
	{"collection://", "the address of a folder read as a collection, kept by DR-0022 item 7"},
}

func TestHelpAndTopicsUseNoRetiredWord(t *testing.T) {
	pages := map[string]string{"help": cmarkfind.FmtHelp(HelpText, "cmarkfind", cmarkfind.Version, cmarkfind.ReleaseDate, cmarkfind.ReleaseHash)}
	for _, tp := range Topics {
		pages[tp.Name] = tp.Summary + "\n" + tp.Body
	}
	var bad []string
lines:
	for name, text := range pages {
		for i, line := range strings.Split(text, "\n") {
			if !retired.MatchString(line) {
				continue
			}
			for _, k := range kept {
				if strings.Contains(line, k.text) {
					continue lines
				}
			}
			bad = append(bad, fmt.Sprintf("%s:%d: ", name, i+1)+strings.TrimSpace(line))
		}
	}
	if len(bad) > 0 {
		t.Errorf("%d lines use a retired word:\n%s", len(bad), strings.Join(bad, "\n"))
	}
}

func TestThereIsADBTopicAndNoCorpusTopic(t *testing.T) {
	var names []string
	for _, tp := range Topics {
		names = append(names, tp.Name)
	}
	got := " " + strings.Join(names, " ") + " "
	if !strings.Contains(got, " db ") || strings.Contains(got, " corpus ") {
		t.Errorf("topics:%s", got)
	}
}

// Every cmarkfind-NAME(7) the help names is a topic that exists.
func TestEveryManualPageReferenceNamesATopic(t *testing.T) {
	have := map[string]bool{}
	pages := map[string]string{"help": cmarkfind.FmtHelp(HelpText, "cmarkfind", cmarkfind.Version, cmarkfind.ReleaseDate, cmarkfind.ReleaseHash)}
	for _, tp := range Topics {
		have[tp.Name] = true
		pages[tp.Name] = tp.Body
	}
	ref := regexp.MustCompile(`cmarkfind-([a-z-]+)\(7\)`)
	for name, text := range pages {
		for _, m := range ref.FindAllStringSubmatch(text, -1) {
			if !have[m[1]] {
				t.Errorf("%s names cmarkfind-%s(7), which is no topic", name, m[1])
			}
		}
	}
}
