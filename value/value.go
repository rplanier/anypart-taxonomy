// Package value reads and writes component values: numbers with SI prefixes and units, ranges
// and tolerances, in either number format, as exact decimals in the base unit.
package value

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Version numbers the value reader; raise it when a change reads text differently, so installs
// read their stored values again.
const Version = 3

// Unit is the base unit a value is measured in.
type Unit string

// Units a value can carry. Plain is a number without a unit.
const (
	Plain      Unit = ""
	Ohm        Unit = "ohm"
	Farad      Unit = "farad"
	Henry      Unit = "henry"
	Volt       Unit = "volt"
	Ampere     Unit = "ampere"
	Watt       Unit = "watt"
	Hertz      Unit = "hertz"
	Metre      Unit = "metre"
	AmpereHour Unit = "ampere_hour"
	Percent    Unit = "percent"
)

// Units lists every measure's base unit, Plain first, in the order the data gives them.
var Units = append([]Unit(nil), table.units...)

// NumberFormat says which characters are the decimal point and the thousands separator.
type NumberFormat string

// Number formats: US is 4,700.5 and Comma is 4.700,5. Any other value reads as US.
const (
	US    NumberFormat = "us"
	Comma NumberFormat = "comma"
)

var (
	// ErrNotAValue means the text does not read as a value.
	ErrNotAValue = errors.New("not a value")
	// ErrUnitMismatch means the text names a unit other than the field's.
	ErrUnitMismatch = errors.New("unit does not match the field")
)

// Options are the field's unit (Plain reads any unit), the number format, and the power of ten a
// number typed without a unit or prefix is read in: -3 reads a bare "12" in a metre field as 12 mm.
// Symmetric reads a lone unsigned number as ±N, as a tolerance field means "1%".
type Options struct {
	Unit         Unit
	Format       NumberFormat
	BareExponent int
	Symmetric    bool
}

// Reading is a value in its base unit: a typical value, with Min and Max when a tolerance was
// given, or a range of Min to Max without a typical value.
type Reading struct {
	Min, Typ, Max *Decimal
	// Tolerance is in percent.
	Tolerance *Decimal
	Unit      Unit
}

type separators struct{ dec, group byte }

func (f NumberFormat) separators() separators {
	if f == Comma {
		return separators{dec: ',', group: '.'}
	}
	return separators{dec: '.', group: ','}
}

var (
	normalizer = strings.NewReplacer(
		"Ω", "Ω", "μ", "µ", "−", "-", "—", "–", "+/-", "±",
		"″", `"`, "”", `"`,
		" ", " ", " ", " ", "\t", " ", "\n", " ", "\r", " ",
	)
	spaces           = regexp.MustCompile(` +`)
	tolerancePattern = regexp.MustCompile(`^(.+?)(?: ?± ?| )([0-9.,]+) ?%$`)
	rangeWord        = regexp.MustCompile(`(?i) to `)
	rkmPattern       = regexp.MustCompile(`^([0-9]{0,3})([rRkKmMgGpPnNuUµ])([0-9]{1,3})([^0-9].*)?$`)
	numberPattern    = regexp.MustCompile(`^([0-9.,]+)(?:[eE]([+-]?[0-9]{1,2}))?(.*)$`)
	fractionPattern  = regexp.MustCompile(`^(?:([0-9]+) )?([0-9]+) ?/ ?([0-9]+)(.*)$`)
	groupedUS        = regexp.MustCompile(`^[1-9][0-9]{0,2}(?:,[0-9]{3})+(?:\.[0-9]+)?$`)
	groupedComma     = regexp.MustCompile(`^[1-9][0-9]{0,2}(?:\.[0-9]{3})+(?:,[0-9]+)?$`)
)

func normalize(s string) string {
	return strings.Trim(spaces.ReplaceAllString(normalizer.Replace(s), " "), " ")
}

// Parse reads value text such as "4k7", "100nF", "4.7k 1%" or "10-20k".
func Parse(text string, opts Options) (Reading, error) {
	if !knownUnit(opts.Unit) {
		return Reading{}, fmt.Errorf("value: unknown unit %q", opts.Unit)
	}
	rd := reader{sp: opts.Format.separators(), field: opts.Unit, bare: opts.BareExponent, symmetric: opts.Symmetric}
	r, err := read(normalize(text), rd)
	if err != nil {
		// A value given in two units, as distributors write sizes ("0.100\" (2.54mm)"), reads by
		// the first and, failing that, by the one in parentheses.
		if m := twoUnits.FindStringSubmatch(normalize(text)); m != nil {
			for _, part := range m[1:] {
				if alt, aerr := read(part, rd); aerr == nil {
					return alt, nil
				}
			}
		}
		return Reading{}, fmt.Errorf("value: %q: %w", text, err)
	}
	if !r.Plausible() && shouting(text) {
		if alt, err := read(normalize(megaAsMilli.ReplaceAllString(text, "${1}m${2}")), rd); err == nil && alt.Plausible() {
			return alt, nil
		}
	}
	return r, nil
}

// twoUnits is a value followed by the same value in other units, in parentheses.
var twoUnits = regexp.MustCompile(`^(.+?) ?\((.+)\)$`)

// megaAsMilli finds an M prefix between a number and its unit.
var megaAsMilli = regexp.MustCompile(`(\d\s*)M([A-ZΩ])`)

// shouting reports whether text has letters and none in lower case, as in distributor
// descriptions ("200MA" for 200 mA), where M cannot be told from m by case.
func shouting(text string) bool {
	letters := false
	for _, r := range text {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsLetter(r) {
			letters = true
		}
	}
	return letters
}

func knownUnit(u Unit) bool {
	for _, k := range Units {
		if k == u {
			return true
		}
	}
	return false
}

// reader is what reading one text needs: the separators, the field's unit, the bare exponent and
// whether a lone number is ±N.
type reader struct {
	sp        separators
	field     Unit
	bare      int
	symmetric bool
}

func read(s string, rd reader) (Reading, error) {
	if s == "" {
		return Reading{}, ErrNotAValue
	}
	if rest, ok := strings.CutPrefix(s, "±"); ok {
		t, err := readTerm(rest, rd)
		if err != nil {
			return Reading{}, err
		}
		if t.signed {
			return Reading{}, ErrNotAValue
		}
		hi := t.number()
		lo := hi.neg()
		return Reading{Min: &lo, Max: &hi, Unit: either(t.unit, rd.field)}, nil
	}
	if m := tolerancePattern.FindStringSubmatch(s); m != nil {
		t, err := readTerm(m[1], rd)
		if err != nil {
			return Reading{}, err
		}
		tol, ok := readNumber(m[2], rd.sp)
		if !ok {
			return Reading{}, ErrNotAValue
		}
		typ := t.number()
		delta := typ.abs().mul(tol).shift(-2)
		lo, hi := typ.sub(delta), typ.add(delta)
		return Reading{Min: &lo, Typ: &typ, Max: &hi, Tolerance: &tol, Unit: either(t.unit, rd.field)}, nil
	}
	if left, right, ok := splitRange(s); ok {
		r, err := readRange(left, right, rd)
		if err == nil {
			return r, nil
		}
		// A hyphen inside a unit ("10 oz-in", "5 N-m") is no range.
		if t, terr := readTerm(s, rd); terr == nil {
			typ := t.number()
			return Reading{Typ: &typ, Unit: either(t.unit, rd.field)}, nil
		}
		return Reading{}, err
	}
	t, err := readTerm(s, rd)
	if err != nil {
		return Reading{}, err
	}
	typ := t.number()
	r := Reading{Typ: &typ, Unit: either(t.unit, rd.field)}
	if rd.symmetric && !t.signed {
		return r.Symmetric(), nil
	}
	return r, nil
}

// Symmetric is the reading with a lone positive number taken as ±N: 1% becomes ±1%. Any other
// reading is returned as it is.
func (r Reading) Symmetric() Reading {
	if r.Typ == nil || r.Min != nil || r.Max != nil || r.Tolerance != nil || r.Typ.Sign() <= 0 {
		return r
	}
	hi := *r.Typ
	lo := hi.neg()
	return Reading{Min: &lo, Max: &hi, Unit: r.Unit}
}

func readRange(left, right string, rd reader) (Reading, error) {
	a, err := readTerm(left, rd)
	if err != nil {
		return Reading{}, err
	}
	b, err := readTerm(right, rd)
	if err != nil {
		return Reading{}, err
	}
	if a.unit != Plain && b.unit != Plain && a.unit != b.unit {
		return Reading{}, ErrNotAValue
	}
	if (a.fraction || b.fraction) && a.bare && b.bare {
		return Reading{}, ErrNotAValue
	}
	if a.bare && !b.bare {
		shared := a
		shared.prefix, shared.mult, shared.conv = b.prefix, b.mult, b.conv
		if shared.number().Cmp(b.number()) <= 0 {
			a = shared
		}
	}
	lo, hi := a.number(), b.number()
	if lo.Cmp(hi) > 0 {
		lo, hi = hi, lo
	}
	return Reading{Min: &lo, Max: &hi, Unit: either(either(a.unit, b.unit), rd.field)}, nil
}

func either(u, fallback Unit) Unit {
	if u != Plain {
		return u
	}
	return fallback
}

func splitRange(s string) (left, right string, ok bool) {
	for _, sep := range []string{"...", "..", "~", "–"} {
		if i := strings.Index(s, sep); i >= 0 {
			return s[:i], s[i+len(sep):], true
		}
	}
	if loc := rangeWord.FindStringIndex(s); loc != nil {
		return s[:loc[0]], s[loc[1]:], true
	}
	for i := 1; i < len(s); i++ {
		if s[i] != '-' || exponentSign(s, i) {
			continue
		}
		return s[:i], s[i+1:], true
	}
	return "", "", false
}

func exponentSign(s string, i int) bool {
	return i >= 2 && (s[i-1] == 'e' || s[i-1] == 'E') && isDigit(s[i-2]) && i+1 < len(s) && isDigit(s[i+1])
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

type term struct {
	mantissa Decimal
	prefix   int
	// mult scales units that are not a power of ten of the base unit: an inch is 254 × 10⁻⁴ m.
	mult     int64
	conv     *conversion
	unit     Unit
	bare     bool
	signed   bool
	fraction bool
}

func (t term) number() Decimal {
	d := t.mantissa
	if t.mult > 1 {
		d = d.mul(newDecimal(big.NewInt(t.mult), 0))
	}
	d = d.shift(t.prefix)
	if t.conv != nil {
		d = t.conv.toBase(d)
	}
	return d
}

var rkmPrefixes = map[string]int{
	"k": 3, "K": 3, "M": 6, "m": -3, "g": 9, "G": 9,
	"p": -12, "P": -12, "n": -9, "N": -9, "u": -6, "U": -6, "µ": -6,
}

func readTerm(s string, rd reader) (term, error) {
	s = strings.Trim(s, " ")
	var t term
	negative := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		t.signed, negative = true, s[0] == '-'
		s = strings.TrimLeft(s[1:], " ")
	}
	compact := strings.ReplaceAll(s, " ", "")
	var err error
	if m := fractionPattern.FindStringSubmatch(s); m != nil {
		err = t.readFraction(m[1], m[2], m[3], m[4], rd)
	} else if m := rkmPattern.FindStringSubmatch(compact); m != nil {
		err = t.readRKM(m[1], m[2], m[3], m[4], rd.field)
	} else {
		err = t.readNumber(compact, rd)
	}
	if err != nil {
		return term{}, err
	}
	if negative {
		t.mantissa = t.mantissa.neg()
	}
	return t, nil
}

func (t *term) readRKM(whole, letter, frac, rest string, field Unit) error {
	t.mantissa = fromDigits(whole, frac)
	if letter == "r" || letter == "R" {
		if field != Plain && field != Ohm {
			return ErrUnitMismatch
		}
		t.unit = Ohm
		if rest != "" {
			if _, err := matchSuffix(rest, Ohm, false); err != nil {
				return ErrNotAValue
			}
		}
		return nil
	}
	t.prefix = rkmPrefixes[letter]
	if rest == "" {
		return nil
	}
	sx, err := matchSuffix(rest, field, false)
	if err != nil {
		return err
	}
	t.unit = sx.unit
	return nil
}

func (t *term) readNumber(s string, rd reader) error {
	m := numberPattern.FindStringSubmatch(s)
	if m == nil {
		return ErrNotAValue
	}
	n, ok := readNumber(m[1], rd.sp)
	if !ok {
		return ErrNotAValue
	}
	if m[2] != "" {
		exp, err := strconv.Atoi(m[2])
		if err != nil {
			return ErrNotAValue
		}
		n = n.shift(exp)
	}
	t.mantissa = n
	return t.readSuffix(m[3], rd)
}

func (t *term) readFraction(whole, num, den, rest string, rd reader) error {
	n, ok := fraction(num, den)
	if !ok {
		return ErrNotAValue
	}
	if whole != "" {
		n = n.add(fromDigits(whole, ""))
	}
	t.mantissa, t.fraction = n, true
	return t.readSuffix(strings.ReplaceAll(rest, " ", ""), rd)
}

func (t *term) readSuffix(s string, rd reader) error {
	if s == "" {
		t.bare, t.prefix = true, rd.bare
		return nil
	}
	sx, err := matchSuffix(s, rd.field, true)
	if err != nil {
		return err
	}
	t.prefix, t.mult, t.conv, t.unit = sx.exp, sx.mult, sx.conv, sx.unit
	return nil
}

func readNumber(tok string, sp separators) (Decimal, bool) {
	if !strings.ContainsAny(tok, "0123456789") {
		return Decimal{}, false
	}
	grouped := groupedUS
	if sp.dec == ',' {
		grouped = groupedComma
	}
	dec := sp.dec
	if grouped.MatchString(tok) {
		tok = strings.ReplaceAll(tok, string(sp.group), "")
	} else {
		switch strings.Count(tok, ".") + strings.Count(tok, ",") {
		case 0:
		case 1:
			dec = tok[strings.IndexAny(tok, ".,")]
		default:
			return Decimal{}, false
		}
	}
	whole, frac, _ := strings.Cut(tok, string(dec))
	return fromDigits(whole, frac), true
}
