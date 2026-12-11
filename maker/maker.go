// Package maker names the company behind a part however a merchant spells it. Other spellings,
// renames and a company's own divisions are aliases (TI, ON Semiconductor, Vishay Dale); a company
// another bought stays a maker of its own (Atmel, Linear Technology).
package maker

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	taxonomy "github.com/rplanier/anypart-taxonomy"
	"github.com/rplanier/anypart-taxonomy/partnumber"
)

// Maker is one company as the list knows it.
type Maker struct {
	// Name is how the maker is shown; Slug is its name for addresses.
	Name, Slug string
	// Wikidata is the maker's Wikidata item, such as Q193412, when known.
	Wikidata string
	// Aliases are other names the maker's parts are sold or listed under.
	Aliases []string
}

type makersFile struct {
	Makers []struct {
		Name     string   `json:"name"`
		Wikidata string   `json:"wikidata"`
		Aliases  []string `json:"aliases"`
		Prefixes []string `json:"prefixes"`
	} `json:"makers"`
}

type prefix struct {
	key   string
	maker int
}

type list struct {
	makers   []Maker
	byKey    map[string]int
	byCore   map[string]int
	prefixes []prefix
}

var all = mustLoad()

func mustLoad() list {
	raw, err := taxonomy.Data.ReadFile("data/makers.json")
	if err != nil {
		panic(fmt.Sprintf("maker: makers.json: %v", err))
	}
	l, err := load(raw)
	if err != nil {
		panic(fmt.Sprintf("maker: makers.json: %v", err))
	}
	return l
}

func load(raw []byte) (list, error) {
	var f makersFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return list{}, err
	}
	l := list{byKey: map[string]int{}, byCore: map[string]int{}}
	for i, m := range f.Makers {
		if m.Name == "" {
			return list{}, fmt.Errorf("maker %d has no name", i)
		}
		for _, n := range append([]string{m.Name}, m.Aliases...) {
			k := partnumber.NormalizeManufacturer(n)
			if k == "" {
				return list{}, fmt.Errorf("%s: %q has no letters or digits", m.Name, n)
			}
			if j, dup := l.byKey[k]; dup && j != i {
				return list{}, fmt.Errorf("%q names both %s and %s", n, f.Makers[j].Name, m.Name)
			}
			l.byKey[k] = i
			if c := partnumber.ManufacturerCore(n); c != "" {
				if j, dup := l.byCore[c]; dup && j != i {
					return list{}, fmt.Errorf("%q reads like both %s and %s", n, f.Makers[j].Name, m.Name)
				}
				l.byCore[c] = i
			}
		}
		for _, p := range m.Prefixes {
			l.prefixes = append(l.prefixes, prefix{partnumber.NormalizeManufacturer(p), i})
		}
		l.makers = append(l.makers, Maker{
			Name: m.Name, Slug: partnumber.ManufacturerSlug(m.Name), Wikidata: m.Wikidata, Aliases: slices.Clone(m.Aliases),
		})
	}
	slices.SortStableFunc(l.prefixes, func(a, b prefix) int { return len(b.key) - len(a.key) })
	return l, nil
}

// All lists every maker in the order the data gives them.
func All() []Maker { return slices.Clone(all.makers) }

// Find is the maker a name stands for: one of its names or aliases, compared without case,
// punctuation or company words, then without words such as USA that merchants add, or a name that starts with one of its prefixes, as every
// "Vishay …" division is Vishay. ok is false for a maker the list does not know.
func Find(name string) (m Maker, ok bool) {
	k := partnumber.NormalizeManufacturer(name)
	if k == "" {
		return Maker{}, false
	}
	if i, found := all.byKey[k]; found {
		return all.makers[i], true
	}
	if i, found := all.byCore[partnumber.ManufacturerCore(name)]; found {
		return all.makers[i], true
	}
	for _, p := range all.prefixes {
		if strings.HasPrefix(k, p.key) {
			return all.makers[p.maker], true
		}
	}
	return Maker{}, false
}
