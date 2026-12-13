// Package numfield reads and shows what is typed into a number field: the field's unit, the unit
// a bare number means there, and the wording each value was written in.
package numfield

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/rplanier/anypart-taxonomy/value"
)

// Rule is how a number field reads text. A number typed without a unit is read in DefaultUnit, a
// unit key of the field's measure such as "inch", or else in the power of ten EntryExponent gives
// (-3 reads 12 as 12 mm in a metre field). Symmetric reads a lone number as ±N.
type Rule struct {
	Unit          value.Unit
	DefaultUnit   string
	EntryExponent *int
	Symmetric     bool
	// Gauge reads wire gauge notation: 22, 22 AWG, #22 and the aught sizes, 1/0 to 4/0, which
	// are 0 to -3.
	Gauge bool
}

// Read reads text typed into a field with rule.
func Read(text string, f value.NumberFormat, rule Rule) (value.Reading, error) {
	if rule.Gauge {
		if r, ok := readGauge(text); ok {
			return r, nil
		}
	}
	if rule.Unit == value.Plain {
		if r, ok := readCount(text, f); ok {
			return r, nil
		}
		if fractionalPrefix.MatchString(text) {
			return value.Reading{}, fmt.Errorf("numfield: %q: a number without a unit takes no fractional prefix", text)
		}
	}
	if rule.DefaultUnit != "" && rule.Unit != value.Plain {
		plain, err := value.Parse(text, value.Options{Unit: value.Plain, Format: f, Symmetric: rule.Symmetric})
		if err == nil && plain.Unit == value.Plain && !hasLetter(text) {
			return inDefaultUnit(plain, rule)
		}
	}
	exp := 0
	if rule.EntryExponent != nil {
		exp = *rule.EntryExponent
	}
	return value.Parse(text, value.Options{Unit: rule.Unit, Format: f, BareExponent: exp, Symmetric: rule.Symmetric})
}

// countText is a count as sellers write it: 40P, 40 pins, 8 positions, 2x20P (40), 100,000 cycles.
var countText = regexp.MustCompile(`(?i)^\s*([0-9]{1,3}(?:,[0-9]{3})+|[0-9]+)\s*(?:[x×*]\s*([0-9]+))?\s*-?\s*(?:p|pins?|pos|positions?|ways?|contacts?|circuits?|pcs|channels?|ch|bits?|cycles?|times)\.?\s*$`)

// countWords are the number words sellers write for small counts: Four channels, Single-channel.
var countWords = map[string]string{
	"single": "1", "one": "1", "dual": "2", "two": "2", "triple": "3", "three": "3", "quad": "4", "four": "4",
	"five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9", "ten": "10", "twelve": "12", "sixteen": "16",
}

// leadingWord is the first word of text, the number word of a count such as "Four channels".
var leadingWord = regexp.MustCompile(`^\s*[A-Za-z]+`)

// fractionalPrefix is a number ending in p, n, µ, u or m, which a field without a unit cannot
// mean as a prefix.
var fractionalPrefix = regexp.MustCompile(`(?i)[0-9]\s*[pnµum]\s*$`)

// readCount reads a count with the word sellers put after it; ok is false for other text.
func readCount(text string, f value.NumberFormat) (value.Reading, bool) {
	m := countText.FindStringSubmatch(text)
	if m == nil {
		w := leadingWord.FindString(text)
		if n, ok := countWords[strings.ToLower(strings.TrimSpace(w))]; ok {
			m = countText.FindStringSubmatch(n + text[len(w):])
		}
	}
	if m == nil {
		return value.Reading{}, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	if err != nil {
		return value.Reading{}, false
	}
	if m[2] != "" {
		k, err := strconv.Atoi(m[2])
		if err != nil {
			return value.Reading{}, false
		}
		n *= k
	}
	r, err := value.Parse(strconv.Itoa(n), value.Options{Unit: value.Plain, Format: f})
	return r, err == nil
}

// gaugeText is a gauge as typed: an optional #, a number or an aught size, an optional AWG.
var gaugeText = regexp.MustCompile(`(?i)^\s*#?\s*(?:(0{2,4})|(\d+)\s*/\s*0|(\d+))\s*(?:awg)?\s*$`)

// gaugeRange is two gauges, as in 22-28 AWG or 1/0-14 AWG.
var gaugeRange = regexp.MustCompile(`(?i)^\s*(#?\s*(?:0{1,4}|\d+\s*/\s*0|\d+))\s*(?:awg)?\s*(?:-|~|to)\s*(#?\s*(?:0{1,4}|\d+\s*/\s*0|\d+))\s*(?:awg)?\s*$`)

// MarkedGauge reports whether text is a wire gauge that says so: 22 AWG, #22 or an aught size, as
// against a bare number that could be anything.
func MarkedGauge(text string) bool {
	m := gaugeText.FindStringSubmatch(text)
	if m == nil {
		return false
	}
	return m[3] == "" || strings.Contains(strings.ToLower(text), "awg") || strings.Contains(text, "#")
}

// readGauge reads a wire gauge: 22 is 22, and the aught sizes, 1/0 to 4/0 or 0 to 0000, run on
// below it as 0 to -3 so that a thicker wire is a smaller number.
func readGauge(text string) (value.Reading, bool) {
	if m := gaugeRange.FindStringSubmatch(text); m != nil {
		a, okA := readGauge(m[1])
		b, okB := readGauge(m[2])
		if okA && okB {
			lo, hi := a.Typ, b.Typ
			if lo.Cmp(*hi) > 0 {
				lo, hi = hi, lo
			}
			return value.Reading{Unit: value.Plain, Min: lo, Max: hi}, true
		}
	}
	m := gaugeText.FindStringSubmatch(text)
	if m == nil {
		return value.Reading{}, false
	}
	n := 0
	switch {
	case m[1] != "":
		n = 1 - len(m[1])
	case m[2] != "":
		if _, err := fmt.Sscanf(m[2], "%d", &n); err != nil || n < 1 || n > 4 {
			return value.Reading{}, false
		}
		n = 1 - n
	default:
		if _, err := fmt.Sscanf(m[3], "%d", &n); err != nil {
			return value.Reading{}, false
		}
	}
	d, err := value.ParseDecimal(fmt.Sprint(n))
	if err != nil {
		return value.Reading{}, false
	}
	return value.Reading{Unit: value.Plain, Typ: &d}, true
}

// inDefaultUnit converts a reading of a bare number to the field's base unit.
func inDefaultUnit(r value.Reading, rule Rule) (value.Reading, error) {
	out := value.Reading{Unit: rule.Unit, Tolerance: r.Tolerance}
	for _, b := range []struct{ in, out **value.Decimal }{{&r.Min, &out.Min}, {&r.Typ, &out.Typ}, {&r.Max, &out.Max}} {
		if *b.in == nil {
			continue
		}
		d, unit, err := value.ToBase(**b.in, rule.DefaultUnit)
		if err != nil {
			return value.Reading{}, fmt.Errorf("numfield: %w", err)
		}
		if unit != rule.Unit {
			return value.Reading{}, fmt.Errorf("numfield: default unit %q is not a unit of %q", rule.DefaultUnit, rule.Unit)
		}
		*b.out = &d
	}
	return out, nil
}

// hasLetter reports whether text has a letter besides an exponent's e: a magnitude or unit follows
// the number, so it is not bare in the default unit.
func hasLetter(text string) bool {
	return strings.ContainsFunc(exponent.ReplaceAllString(text, ""), unicode.IsLetter)
}

var exponent = regexp.MustCompile(`[0-9.][eE][+-]?[0-9]+`)

// Bare reports whether text is a number written without a unit.
func Bare(text string, f value.NumberFormat) bool {
	r, err := value.Parse(text, value.Options{Unit: value.Plain, Format: f})
	return err == nil && r.Unit == value.Plain
}

// Show is how a value shows wherever it is named: as it was written, its unit tidied, with the field's default
// unit added to a number written bare, and the ± a tolerance field keeps. A reading nobody typed
// shows in the default unit too.
func Show(written *string, r value.Reading, f value.NumberFormat, rule Rule) string {
	if rule.Gauge {
		if text, ok := showGauge(written, r); ok {
			return text
		}
	}
	if written == nil {
		return showDefault(r, f, rule)
	}
	if rule.Symmetric && !strings.Contains(*written, "±") && !strings.Contains(*written, "+/-") {
		return r.Format(f)
	}
	if rule.Unit == value.Plain || !Bare(*written, f) || (rule.DefaultUnit != "" && hasLetter(*written)) || inOtherUnit(*written, rule.Unit) {
		return value.Tidy(*written, rule.Unit)
	}
	if rule.DefaultUnit != "" {
		if symbol, ok := symbolOf(rule); ok {
			return *written + " " + symbol
		}
	}
	return r.Format(f)
}

// Written is text as it is kept: a number typed alone gets the unit it was read in after it, so it
// keeps its meaning if the field changes: the field's default unit, or the unit of the power of
// ten it sets (12 mm). A tolerance is written ±1%. A number with only a prefix (4k7, 20u) is kept
// as typed: a prefix fits only the measure's own unit.
// Text with a unit, plain numbers, gauges and text that does not read are kept as they are.
func Written(text string, f value.NumberFormat, rule Rule) string {
	text = strings.TrimSpace(text)
	if rule.Unit == value.Plain || rule.Gauge || !Bare(text, f) || hasLetter(text) {
		return text
	}
	if _, err := Read(text, f, rule); err != nil {
		return text
	}
	if symbol, ok := symbolOf(rule); ok && symbol != "" && !rule.Symmetric {
		return text + " " + symbol
	}
	exp := 0
	if rule.EntryExponent != nil {
		exp = *rule.EntryExponent
	}
	if symbol, ok := value.UnitText(exp, rule.Unit); ok && !rule.Symmetric {
		return text + " " + symbol
	}
	r, err := Read(text, f, rule)
	if err != nil {
		return text
	}
	return r.Format(f)
}

// IsGaugeKey reports whether the taxonomy field with key holds wire gauges.
func IsGaugeKey(key string) bool { return key == "wire-gauge" || key == "wire-range" }

// showGauge shows a gauge with AWG after it: as written when it was, else 22, or 1/0 to 4/0 for
// the aught sizes, kept as 0 to -3.
func showGauge(written *string, r value.Reading) (string, bool) {
	if written != nil {
		if strings.Contains(strings.ToLower(*written), "awg") {
			return *written, true
		}
		return strings.TrimSpace(*written) + " AWG", true
	}
	one := func(d *value.Decimal) (string, bool) {
		var n int
		if d == nil {
			return "", false
		}
		if _, err := fmt.Sscanf(d.String(), "%d", &n); err != nil || d.String() != fmt.Sprint(n) {
			return "", false
		}
		if n <= 0 {
			return fmt.Sprintf("%d/0", 1-n), true
		}
		return fmt.Sprint(n), true
	}
	if g, ok := one(r.Typ); ok {
		return g + " AWG", true
	}
	lo, okLo := one(r.Max)
	hi, okHi := one(r.Min)
	if okLo && okHi {
		return lo + "–" + hi + " AWG", true
	}
	return "", false
}

// inOtherUnit reports whether text ends in the symbol of a unit of unit's measure other than the
// base, such as the K of 3470K in a field kept in degrees Celsius. Alone, the letter reads as a
// magnitude, so the number looks bare.
func inOtherUnit(text string, unit value.Unit) bool {
	m, ok := value.MeasureOf(unit)
	if !ok {
		return false
	}
	tail := strings.TrimSpace(text[len(strings.TrimRightFunc(text, func(r rune) bool { return !unicode.IsDigit(r) })):])
	for _, u := range m.Units {
		if u.Key != string(m.Base) && tail == u.Symbol {
			return true
		}
	}
	return false
}

func showDefault(r value.Reading, f value.NumberFormat, rule Rule) string {
	if rule.DefaultUnit == "" || r.Typ == nil || r.Tolerance != nil {
		return r.Format(f)
	}
	d, err := value.FromBase(*r.Typ, rule.DefaultUnit)
	if err != nil {
		return r.Format(f)
	}
	symbol, ok := symbolOf(rule)
	if !ok {
		return r.Format(f)
	}
	return plainNumber(d, f) + " " + symbol
}

func symbolOf(rule Rule) (string, bool) {
	m, ok := value.MeasureOf(rule.Unit)
	if !ok {
		return "", false
	}
	for _, u := range m.Units {
		if u.Key == rule.DefaultUnit {
			return u.Symbol, true
		}
	}
	return "", false
}

func plainNumber(d value.Decimal, f value.NumberFormat) string {
	return value.Format(d, value.Plain, f)
}

// leadingNumber is the number a label starts with: "8" of "8-Bit", "1/4" of "1/4 Watt", "28–32" of
// "28–32 AWG".
var leadingNumber = regexp.MustCompile(`^[0-9][0-9.,]*(?:/[0-9]+)?(?:\s?[-–]\s?[0-9][0-9.,]*)?`)

// Extract reads the number a label such as "5 mm Shaft", "8-Bit" or "1/4" starts with, in what
// the label wrote of it, and returns that text with the reading. It is for converting values a
// choice field held to a number field; false when the label does not start with a number.
func Extract(label string, f value.NumberFormat, rule Rule) (value.Reading, string, bool) {
	label = strings.TrimSpace(label)
	var candidates []string
	if rule.Unit != value.Plain {
		words := strings.Fields(label)
		for n := len(words); n > 0; n-- {
			candidates = append(candidates, strings.Join(words[:n], " "))
		}
	}
	if run := leadingNumber.FindString(label); run != "" {
		candidates = append(candidates, run)
	}
	for _, c := range candidates {
		r, err := Read(c, f, rule)
		if err != nil || (rule.Unit == value.Plain && r.Unit != value.Plain) || !complete(r) {
			continue
		}
		if r.Unit != rule.Unit {
			continue
		}
		return r, c, true
	}
	return value.Reading{}, "", false
}

// complete reports whether r holds a typical value or both ends of a range.
func complete(r value.Reading) bool { return r.Typ != nil || (r.Min != nil && r.Max != nil) }
