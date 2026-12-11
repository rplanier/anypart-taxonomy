package value

import (
	"math/big"
	"strings"
)

// Format renders a base-unit number for display, such as "4.7 kΩ" or "1,000 µF", with every
// digit kept.
func Format(d Decimal, u Unit, f NumberFormat) string {
	return join(split(d, u, f.separators()))
}

// Format renders the reading for display: "4.7 kΩ ±1%", "10–20 kΩ" or "±5 V".
func (r Reading) Format(f NumberFormat) string {
	sp := f.separators()
	switch {
	case r.Typ != nil:
		s := join(split(*r.Typ, r.Unit, sp))
		if r.Tolerance != nil {
			s += " ±" + localize(r.Tolerance.String(), sp) + "%"
		}
		return s
	case r.Min != nil && r.Max != nil:
		if r.Max.Sign() > 0 && r.Min.Cmp(r.Max.neg()) == 0 {
			return "±" + join(split(*r.Max, r.Unit, sp))
		}
		lo, loSuffix := split(*r.Min, r.Unit, sp)
		hi, hiSuffix := split(*r.Max, r.Unit, sp)
		if loSuffix == hiSuffix {
			return join(lo+"–"+hi, hiSuffix)
		}
		return join(lo, loSuffix) + "–" + join(hi, hiSuffix)
	}
	return ""
}

func split(d Decimal, u Unit, sp separators) (number, suffix string) {
	exps, ok := table.displayExponents[u]
	if !ok {
		exps = table.displayExponents[Plain]
	}
	exp := 0
	if d.Sign() != 0 {
		exp = exps[0]
		size := d.abs()
		for _, e := range exps {
			if size.Cmp(Decimal{coef: big.NewInt(1), exp: e}) >= 0 {
				exp = e
			}
		}
	}
	return localize(d.shift(-exp).String(), sp), table.displayPrefixes[exp] + table.displayUnits[u]
}

func join(number, suffix string) string {
	if suffix == "" || suffix == "%" {
		return number + suffix
	}
	return number + " " + suffix
}

func localize(plain string, sp separators) string {
	sign, rest := "", plain
	if strings.HasPrefix(rest, "-") {
		sign, rest = "-", rest[1:]
	}
	whole, frac, hasFrac := strings.Cut(rest, ".")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(sp.group)
		}
		b.WriteRune(c)
	}
	out := sign + b.String()
	if hasFrac {
		out += string(sp.dec) + frac
	}
	return out
}

// Plausible reports whether every number of the reading is zero or lies where parts of its unit
// are made: from the smallest display prefix up to below a thousand of the largest, so 100 nΩ
// and 4.7 kF are not plausible while 1 mΩ and 2.2 MΩ are. A reading without a unit always is.
func (r Reading) Plausible() bool {
	exps, ok := table.displayExponents[r.Unit]
	if !ok || r.Unit == Plain {
		return true
	}
	lo := Decimal{coef: big.NewInt(1), exp: exps[0]}
	hi := Decimal{coef: big.NewInt(1), exp: exps[len(exps)-1] + 3}
	for _, d := range []*Decimal{r.Min, r.Typ, r.Max} {
		if d == nil || d.Sign() == 0 {
			continue
		}
		size := d.abs()
		if size.Cmp(lo) < 0 || size.Cmp(hi) >= 0 {
			return false
		}
	}
	return true
}
