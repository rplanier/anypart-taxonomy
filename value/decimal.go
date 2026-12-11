package value

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// Decimal is an exact decimal number, coef × 10^exp. The zero value is 0.
type Decimal struct {
	coef *big.Int
	exp  int
}

var (
	bigTen         = big.NewInt(10)
	decimalPattern = regexp.MustCompile(`^(-?)([0-9]+)(?:\.([0-9]+))?$`)
)

// ParseDecimal reads a plain decimal such as "4700", "-0.5" or "0.0000001".
func ParseDecimal(s string) (Decimal, error) {
	m := decimalPattern.FindStringSubmatch(s)
	if m == nil {
		return Decimal{}, fmt.Errorf("value: %q is not a plain decimal: %w", s, ErrNotAValue)
	}
	d := fromDigits(m[2], m[3])
	if m[1] == "-" {
		d = d.neg()
	}
	return d, nil
}

func fromDigits(whole, frac string) Decimal {
	coef, _ := new(big.Int).SetString("0"+whole+frac, 10)
	return newDecimal(coef, -len(frac))
}

// fraction reads num/den exactly when its decimal terminates, and rounded to three places when
// it does not. A zero denominator is not a number.
func fraction(num, den string) (Decimal, bool) {
	n, _ := new(big.Int).SetString(num, 10)
	d, _ := new(big.Int).SetString(den, 10)
	if d.Sign() == 0 {
		return Decimal{}, false
	}
	g := new(big.Int).GCD(nil, nil, n, d)
	n.Quo(n, g)
	d.Quo(d, g)
	places, rest := 0, new(big.Int).Set(d)
	for _, p := range []int64{2, 5} {
		factor, count := big.NewInt(p), 0
		for new(big.Int).Rem(rest, factor).Sign() == 0 {
			rest.Quo(rest, factor)
			count++
		}
		places = max(places, count)
	}
	if rest.Cmp(big.NewInt(1)) == 0 {
		scaled := n.Mul(n, new(big.Int).Exp(bigTen, big.NewInt(int64(places)), nil))
		return newDecimal(scaled.Quo(scaled, d), -places), true
	}
	twice := new(big.Int).Mul(d, big.NewInt(2))
	rounded := n.Mul(n, big.NewInt(2000))
	rounded.Add(rounded, d).Quo(rounded, twice)
	return newDecimal(rounded, -3), true
}

func newDecimal(coef *big.Int, exp int) Decimal {
	if coef.Sign() == 0 {
		return Decimal{}
	}
	c := new(big.Int).Set(coef)
	q, r := new(big.Int), new(big.Int)
	for {
		q.QuoRem(c, bigTen, r)
		if r.Sign() != 0 {
			break
		}
		c.Set(q)
		exp++
	}
	return Decimal{coef: c, exp: exp}
}

func (d Decimal) bigInt() *big.Int {
	if d.coef == nil {
		return new(big.Int)
	}
	return d.coef
}

// Sign returns -1, 0 or +1.
func (d Decimal) Sign() int { return d.bigInt().Sign() }

// Cmp compares d and e: -1 when d < e, 0 when equal, +1 when d > e.
func (d Decimal) Cmp(e Decimal) int { return d.sub(e).Sign() }

// String renders the number in plain decimal form, without an exponent.
func (d Decimal) String() string {
	if d.Sign() == 0 {
		return "0"
	}
	sign := ""
	if d.Sign() < 0 {
		sign = "-"
	}
	digits := new(big.Int).Abs(d.coef).String()
	if d.exp >= 0 {
		return sign + digits + strings.Repeat("0", d.exp)
	}
	n := -d.exp
	if len(digits) <= n {
		digits = strings.Repeat("0", n-len(digits)+1) + digits
	}
	return sign + digits[:len(digits)-n] + "." + digits[len(digits)-n:]
}

// Shift multiplies d by 10^n.
func (d Decimal) Shift(n int) Decimal { return d.shift(n) }

func (d Decimal) shift(n int) Decimal {
	if d.Sign() == 0 {
		return d
	}
	return Decimal{coef: d.coef, exp: d.exp + n}
}

func (d Decimal) neg() Decimal { return newDecimal(new(big.Int).Neg(d.bigInt()), d.exp) }

func (d Decimal) abs() Decimal { return newDecimal(new(big.Int).Abs(d.bigInt()), d.exp) }

func (d Decimal) mul(e Decimal) Decimal {
	return newDecimal(new(big.Int).Mul(d.bigInt(), e.bigInt()), d.exp+e.exp)
}

func (d Decimal) add(e Decimal) Decimal {
	exp := min(d.exp, e.exp)
	return newDecimal(new(big.Int).Add(d.scaled(exp), e.scaled(exp)), exp)
}

func (d Decimal) sub(e Decimal) Decimal { return d.add(e.neg()) }

func (d Decimal) scaled(exp int) *big.Int {
	p := new(big.Int).Exp(bigTen, big.NewInt(int64(d.exp-exp)), nil)
	return p.Mul(p, d.bigInt())
}
