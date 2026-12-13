package value

import (
	"encoding/json"
	"fmt"
	"math/big"

	taxonomy "github.com/rplanier/anypart-taxonomy"
)

// Measure is a kind of quantity, such as Length, with the unit its values are kept in and every
// unit it can be read or shown in.
type Measure struct {
	Key   string
	Label string
	// Base is the unit values are kept in; it is also the Unit a reading of this measure carries.
	Base   Unit
	Symbol string
	Units  []UnitInfo
}

// UnitInfo is one unit of a measure: its key, its name and the symbol it is shown with.
type UnitInfo struct {
	Key    string
	Label  string
	Symbol string
}

type measuresFile struct {
	PrefixSymbols   []prefixWord `json:"prefix_symbols"`
	PrefixWords     []prefixWord `json:"prefix_words"`
	DisplayPrefixes []struct {
		Exp    int    `json:"exp"`
		Symbol string `json:"symbol"`
	} `json:"display_prefixes"`
	Measures []struct {
		Key              string     `json:"key"`
		Label            string     `json:"label"`
		Base             Unit       `json:"base"`
		Symbol           string     `json:"symbol"`
		DisplayExponents []int      `json:"display_exponents"`
		Units            []unitSpec `json:"units"`
	} `json:"measures"`
}

type unitSpec struct {
	Key            string   `json:"key"`
	Label          string   `json:"label"`
	Symbol         string   `json:"symbol"`
	Factor         string   `json:"factor"`
	Offset         string   `json:"offset"`
	SIPrefixes     bool     `json:"si_prefixes"`
	MilliReadsMega bool     `json:"milli_reads_mega"`
	Symbols        []string `json:"symbols"`
	Words          []string `json:"words"`
	Spellings      []struct {
		Texts          []string `json:"texts"`
		Factor         string   `json:"factor"`
		BeforePrefixes bool     `json:"before_prefixes"`
	} `json:"spellings"`
}

// conversion turns a number in some unit into the base unit: (x + offset) × num / den.
type conversion struct {
	offset   Decimal
	num, den *big.Int
}

// convertedPlaces is how many decimal places a conversion keeps when its result does not end,
// as with °F to °C.
const convertedPlaces = 6

func (c *conversion) toBase(d Decimal) Decimal {
	return ratio(d.add(c.offset), c.num, c.den)
}

func (c *conversion) fromBase(d Decimal) Decimal {
	return ratio(d, c.den, c.num).sub(c.offset)
}

// ratio is d × num / den, exact when it ends and rounded half away from zero otherwise.
func ratio(d Decimal, num, den *big.Int) Decimal {
	r := new(big.Rat).SetFrac(new(big.Int).Mul(d.bigInt(), num), new(big.Int).Set(den))
	if d.exp >= 0 {
		r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(bigTen, big.NewInt(int64(d.exp)), nil)))
	} else {
		r.Quo(r, new(big.Rat).SetInt(new(big.Int).Exp(bigTen, big.NewInt(int64(-d.exp)), nil)))
	}
	if exact, ok := fraction(r.Num().String(), r.Denom().String()); ok && terminates(r.Denom()) {
		return exact
	}
	scale := new(big.Int).Exp(bigTen, big.NewInt(convertedPlaces), nil)
	n := new(big.Int).Mul(r.Num(), scale)
	n.Mul(n, big.NewInt(2))
	twice := new(big.Int).Mul(r.Denom(), big.NewInt(2))
	if n.Sign() < 0 {
		n.Sub(n, r.Denom())
	} else {
		n.Add(n, r.Denom())
	}
	return newDecimal(n.Quo(n, twice), -convertedPlaces)
}

func terminates(den *big.Int) bool {
	rest := new(big.Int).Set(den)
	for _, p := range []int64{2, 5} {
		f := big.NewInt(p)
		for new(big.Int).Rem(rest, f).Sign() == 0 {
			rest.Quo(rest, f)
		}
	}
	return rest.Cmp(big.NewInt(1)) == 0
}

// unitTable is everything measures.json says, read once.
type unitTable struct {
	measures         []Measure
	units            []Unit
	measureOf        map[Unit]Measure
	rank             map[Unit]int
	conversions      map[string]*conversion
	baseOf           map[string]Unit
	displayExponents map[Unit][]int
	displayPrefixes  map[int]string
	displayUnits     map[Unit]string
	suffixes         []suffix
	tidy             map[string]tidyUnit
}

var table = mustLoad()

func mustLoad() unitTable {
	raw, err := taxonomy.Data.ReadFile("data/measures.json")
	if err != nil {
		panic(fmt.Sprintf("value: measures.json: %v", err))
	}
	t, err := load(raw)
	if err != nil {
		panic(fmt.Sprintf("value: measures.json: %v", err))
	}
	return t
}

func load(raw []byte) (unitTable, error) {
	var f measuresFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return unitTable{}, err
	}
	t := unitTable{
		units: []Unit{Plain}, measureOf: map[Unit]Measure{}, rank: map[Unit]int{}, conversions: map[string]*conversion{},
		baseOf: map[string]Unit{}, displayExponents: map[Unit][]int{Plain: {0}}, displayPrefixes: map[int]string{},
		displayUnits: map[Unit]string{}, tidy: map[string]tidyUnit{},
	}
	for _, p := range f.DisplayPrefixes {
		t.displayPrefixes[p.Exp] = p.Symbol
	}
	b := suffixBuilder{prefixSymbols: f.PrefixSymbols, prefixWords: f.PrefixWords}
	for _, m := range f.Measures {
		if m.Key == "" || m.Base == "" || len(m.Units) == 0 {
			return unitTable{}, fmt.Errorf("measure %q is incomplete", m.Key)
		}
		if _, dup := t.measureOf[m.Base]; dup {
			return unitTable{}, fmt.Errorf("measure %q: base %q is used twice", m.Key, m.Base)
		}
		ms := Measure{Key: m.Key, Label: m.Label, Base: m.Base, Symbol: m.Symbol}
		for _, u := range m.Units {
			if _, dup := t.baseOf[u.Key]; dup {
				return unitTable{}, fmt.Errorf("unit %q is listed twice", u.Key)
			}
			c, err := newConversion(u.Factor, u.Offset)
			if err != nil {
				return unitTable{}, fmt.Errorf("unit %q: %w", u.Key, err)
			}
			t.conversions[u.Key], t.baseOf[u.Key] = c, m.Base
			ms.Units = append(ms.Units, UnitInfo{Key: u.Key, Label: u.Label, Symbol: u.Symbol})
			t.tidy[u.Key] = newTidyUnit(u)
			if err := b.add(u, m.Base, c); err != nil {
				return unitTable{}, fmt.Errorf("unit %q: %w", u.Key, err)
			}
		}
		if ms.Units[0].Key != string(m.Base) {
			return unitTable{}, fmt.Errorf("measure %q: its first unit must be its base", m.Key)
		}
		t.measures = append(t.measures, ms)
		t.units = append(t.units, m.Base)
		t.measureOf[m.Base] = ms
		t.rank[m.Base] = len(t.measures) - 1
		t.displayExponents[m.Base] = m.DisplayExponents
		t.displayUnits[m.Base] = m.Symbol
	}
	t.suffixes = b.build()
	return t, nil
}

// newConversion reads a factor ("0.0254", "5/9"; empty is 1) and an offset ("-32"; empty is 0).
func newConversion(factor, offset string) (*conversion, error) {
	c := &conversion{num: big.NewInt(1), den: big.NewInt(1)}
	if factor != "" {
		r, ok := new(big.Rat).SetString(factor)
		if !ok || r.Sign() <= 0 {
			return nil, fmt.Errorf("factor %q is not a positive number", factor)
		}
		c.num, c.den = r.Num(), r.Denom()
	}
	if offset != "" {
		d, err := ParseDecimal(offset)
		if err != nil {
			return nil, fmt.Errorf("offset %q is not a number", offset)
		}
		c.offset = d
	}
	return c, nil
}

// scale is the conversion as a power of ten and a whole multiplier when it is one, as an inch
// is 254 × 10⁻⁴ m; ok is false for a conversion with an offset or a factor that does not end.
func (c *conversion) scale() (exp int, mult int64, ok bool) {
	if c.offset.Sign() != 0 || !terminates(c.den) {
		return 0, 0, false
	}
	d, _ := fraction(c.num.String(), c.den.String())
	coef := d.bigInt()
	if !coef.IsInt64() {
		return 0, 0, false
	}
	return d.exp, coef.Int64(), true
}

// Measures lists every measure in the order the data gives them.
func Measures() []Measure { return append([]Measure(nil), table.measures...) }

// MeasureOf is the measure whose base unit is u.
func MeasureOf(u Unit) (Measure, bool) {
	m, ok := table.measureOf[u]
	return m, ok
}

// UnitText is how a number in base unit u times ten to exp is labelled: -3 in metres is "mm".
// False when the exponent has no prefix or the unit no symbol.
func UnitText(exp int, u Unit) (string, bool) {
	prefix, ok := table.displayPrefixes[exp]
	symbol := table.displayUnits[u]
	if (!ok && exp != 0) || symbol == "" {
		return "", false
	}
	return prefix + symbol, true
}

// ToBase converts a number in the named unit ("inch", "fahrenheit") to its measure's base unit.
func ToBase(d Decimal, unit string) (Decimal, Unit, error) {
	c, ok := table.conversions[unit]
	if !ok {
		return Decimal{}, Plain, fmt.Errorf("value: unknown unit %q", unit)
	}
	return c.toBase(d), table.baseOf[unit], nil
}

// FromBase converts a number in its measure's base unit to the named unit, for showing a value
// in the unit a field displays.
func FromBase(d Decimal, unit string) (Decimal, error) {
	c, ok := table.conversions[unit]
	if !ok {
		return Decimal{}, fmt.Errorf("value: unknown unit %q", unit)
	}
	return c.fromBase(d), nil
}
