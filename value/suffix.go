package value

import (
	"fmt"
	"strings"
)

type suffix struct {
	text, lower string
	// exactFirst keeps m (milli) and M (mega) apart while the rest is read case-insensitively.
	exactFirst bool
	exp        int
	mult       int64
	// conv converts units that are no power of ten and whole multiple of the base unit, such as
	// °F; it is nil for the rest.
	conv *conversion
	unit Unit
	// key is the unit written, prefix the power of ten its prefix adds, and unitText the unit's
	// own spelling without the prefix; Tidy rewrites a value from them.
	key      string
	prefix   int
	unitText string
}

type prefixWord struct {
	Text  string `json:"text"`
	Exp   int    `json:"exp"`
	Exact bool   `json:"exact_case"`
}

type unitWord struct {
	key       string
	text      string
	unit      Unit
	exp       int
	mult      int64
	milliMega bool
}

// suffixBuilder lists every way to write a prefix and unit after a number, in the order they are
// tried: bare SI units, then those units with each prefix, then fixed spellings, then the units
// that take no prefixes. A bare unit spelled like a prefix (g for grams) comes last of all, so a
// field that takes any unit reads the prefix, as it always has.
type suffixBuilder struct {
	prefixSymbols, prefixWords []prefixWord
	siSymbols, siWords         []unitWord
	before, fixed, plain       []suffix
}

func (b *suffixBuilder) add(u unitSpec, base Unit, c *conversion) error {
	exp, mult, scaled := c.scale()
	if u.SIPrefixes {
		if !scaled {
			return fmt.Errorf("a unit with an offset takes no prefixes")
		}
		for _, w := range u.Symbols {
			b.siSymbols = append(b.siSymbols, unitWord{u.Key, w, base, exp, mult, u.MilliReadsMega})
		}
		for _, w := range u.Words {
			b.siWords = append(b.siWords, unitWord{u.Key, w, base, exp, mult, u.MilliReadsMega})
		}
	} else {
		for _, w := range append(append([]string{}, u.Symbols...), u.Words...) {
			b.plain = append(b.plain, newSuffix(w, false, exp, mult, c, scaled, base).of(u.Key, 0, w))
		}
	}
	for _, sp := range u.Spellings {
		sc, err := newConversion(sp.Factor, "")
		if err != nil {
			return err
		}
		e, m, ok := sc.scale()
		if !ok || !scaled {
			return fmt.Errorf("spelling %v: factor must be a whole multiple of a power of ten", sp.Texts)
		}
		for _, w := range sp.Texts {
			s := newSuffix(w, false, exp+e, mult*m, nil, true, base)
			if m == 1 {
				s = s.of(u.Key, e, w)
			}
			if sp.BeforePrefixes {
				b.before = append(b.before, s)
			} else {
				b.fixed = append(b.fixed, s)
			}
		}
	}
	return nil
}

func newSuffix(text string, exact bool, exp int, mult int64, c *conversion, scaled bool, u Unit) suffix {
	s := suffix{text: text, lower: strings.ToLower(text), exactFirst: exact, exp: exp, mult: mult, unit: u}
	if !scaled {
		s.exp, s.mult, s.conv = 0, 1, c
	}
	return s
}

func (s suffix) of(key string, prefix int, unitText string) suffix {
	s.key, s.prefix, s.unitText = key, prefix, unitText
	return s
}

func (b *suffixBuilder) build() []suffix {
	var out, late []suffix
	isPrefix := map[string]bool{}
	for _, p := range b.prefixSymbols {
		isPrefix[strings.ToLower(p.Text)] = true
	}
	all := append(append([]unitWord{}, b.siSymbols...), b.siWords...)
	for _, u := range all {
		s := newSuffix(u.text, false, u.exp, u.mult, nil, true, u.unit).of(u.key, 0, u.text)
		if isPrefix[s.lower] {
			late = append(late, s)
			continue
		}
		out = append(out, s)
	}
	out = append(out, b.before...)
	for _, p := range b.prefixSymbols {
		out = append(out, newSuffix(p.Text, p.Exact, p.Exp, 1, nil, true, Plain))
		for _, u := range all {
			if p.Text == "m" && u.milliMega {
				// mhz in any case is MHz: no one stocks millihertz parts.
				out = append(out, newSuffix(p.Text+u.text, false, u.exp+6, u.mult, nil, true, u.unit).of(u.key, 6, u.text))
				continue
			}
			out = append(out, newSuffix(p.Text+u.text, p.Exact, u.exp+p.Exp, u.mult, nil, true, u.unit).of(u.key, p.Exp, u.text))
		}
	}
	for _, p := range b.prefixWords {
		out = append(out, newSuffix(p.Text, false, p.Exp, 1, nil, true, Plain))
		for _, u := range b.siWords {
			out = append(out, newSuffix(p.Text+u.text, false, u.exp+p.Exp, u.mult, nil, true, u.unit).of(u.key, p.Exp, u.text))
		}
	}
	out = append(out, b.fixed...)
	out = append(out, b.plain...)
	return append(out, late...)
}

func (c suffix) matches(s, lower string, partial bool) bool {
	if c.exactFirst && s[0] != c.text[0] {
		return false
	}
	if partial {
		return lower != c.lower && strings.HasPrefix(c.lower, lower)
	}
	return lower == c.lower
}

func compatible(u, field Unit) bool { return u == Plain || field == Plain || u == field }

// matchSuffix reads the prefix and unit after a number. A complete word or symbol wins, the
// field's own unit first (m is metres in a length field and milli elsewhere); failing that, an
// unfinished word reads when every way to finish it agrees on the prefix.
func matchSuffix(s string, field Unit, withPrefix bool) (suffix, error) {
	lower := strings.ToLower(s)
	seen := false
	var first *suffix
	for i, c := range table.suffixes {
		if (withPrefix || c.exp == 0) && c.matches(s, lower, false) {
			seen = true
			if field != Plain && c.unit == field {
				return c, nil
			}
			if first == nil && compatible(c.unit, field) {
				first = &table.suffixes[i]
			}
		}
	}
	if first != nil {
		return *first, nil
	}
	var found []suffix
	for _, c := range table.suffixes {
		if (withPrefix || c.exp == 0) && c.matches(s, lower, true) {
			seen = true
			if compatible(c.unit, field) {
				found = append(found, c)
			}
		}
	}
	if len(found) == 0 {
		if seen {
			return suffix{}, ErrUnitMismatch
		}
		return suffix{}, ErrNotAValue
	}
	if !agree(found) {
		found = earliestMeasure(found)
		if !agree(found) {
			return suffix{}, ErrNotAValue
		}
	}
	units := map[Unit]bool{}
	for _, c := range found {
		if c.unit != Plain {
			units[c.unit] = true
		}
	}
	read := suffix{exp: found[0].exp, mult: found[0].mult, conv: found[0].conv, unit: field}
	if len(units) == 1 {
		for u := range units {
			read.unit = u
		}
	}
	return read, nil
}

func agree(found []suffix) bool {
	for _, c := range found {
		if c.exp != found[0].exp || c.mult != found[0].mult || c.conv != found[0].conv {
			return false
		}
	}
	return true
}

// earliestMeasure keeps, of the units an unfinished word could finish as, only the measure the
// data lists first, with the bare prefixes: "4.7 o" reads as ohms, not ounces.
func earliestMeasure(found []suffix) []suffix {
	first := len(table.measures)
	for _, c := range found {
		if r, ok := table.rank[c.unit]; ok && c.unit != Plain {
			first = min(first, r)
		}
	}
	var kept []suffix
	for _, c := range found {
		if c.unit == Plain || table.rank[c.unit] == first {
			kept = append(kept, c)
		}
	}
	return kept
}
