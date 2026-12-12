package value

import (
	"regexp"
	"strings"
)

// tidyUnit is how Tidy writes a unit: its symbol, and the spellings it replaces with it. Other
// spellings, such as VAC, say more than the symbol and are kept.
type tidyUnit struct {
	symbol    string
	spellings map[string]bool
}

func newTidyUnit(u unitSpec) tidyUnit {
	t := tidyUnit{symbol: u.Symbol, spellings: map[string]bool{strings.ToLower(u.Symbol): true}}
	for _, w := range u.Words {
		t.spellings[strings.ToLower(w)] = true
	}
	for _, sp := range u.Spellings {
		for _, w := range sp.Texts {
			t.spellings[strings.ToLower(w)] = true
		}
	}
	return t
}

// oneValue is a single number and the unit written after it: "50V", "10 kOhms", "1/4W", "±10%".
var oneValue = regexp.MustCompile(`^\s*([±+-]?\s*[0-9][0-9.,]*(?:/[0-9]+)?)\s*([^0-9\s~–-][^0-9~–]*?)\s*$`)

// unspaced are the units written against the number.
var unspaced = map[string]bool{"%": true, "°": true, `"`: true, "″": true, "'": true, "′": true}

// Tidy writes a value typed into a field kept in unit the standard way while keeping the number,
// the prefix and the unit it was written in: "50V" is "50 V", "10 kOhms" is "10 kΩ", "0.1uF" is
// "0.1 µF" and "1/4W" is "1/4 W". A spelling that says more than the symbol, such as VAC, and any
// text that is not one number and its unit stay as written.
func Tidy(text string, unit Unit) string {
	m := oneValue.FindStringSubmatch(text)
	if unit == Plain || m == nil {
		return text
	}
	number, written := strings.TrimSpace(m[1]), m[2]
	sx, err := matchSuffix(written, unit, true)
	if err != nil || sx.key == "" || sx.unit != unit {
		return text
	}
	t := table.tidy[sx.key]
	if unspaced[sx.unitText] {
		return number + written
	}
	symbol := t.symbol
	if !t.spellings[strings.ToLower(sx.unitText)] {
		symbol = written[len(written)-len(sx.unitText):]
	}
	prefix := ""
	if sx.prefix != 0 {
		p, ok := table.displayPrefixes[sx.prefix]
		if !ok {
			return text
		}
		prefix = p
	}
	out := prefix + symbol
	if unspaced[out] {
		return number + out
	}
	return number + " " + out
}
