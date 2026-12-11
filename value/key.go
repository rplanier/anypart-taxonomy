package value

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// ErrKeyRange means a number is too large or too small to have a key.
var ErrKeyRange = errors.New("value: number out of key range")

// keyBias shifts a decimal exponent from -500..499 into three digits.
const keyBias = 500

// Key encodes d as text that sorts byte by byte in the order of the numbers, so a database
// compares exact decimals as plain text: a sign mark ("1" negative, "2" zero, "3" positive),
// three exponent digits, then the significant digits. Negative numbers have their exponent and
// digits complemented and end in "~", which sorts after every digit.
func (d Decimal) Key() (string, error) {
	if d.Sign() == 0 {
		return "2", nil
	}
	digits := new(big.Int).Abs(d.coef).String()
	e := d.exp + len(digits) + keyBias
	if e < 0 || e > 999 {
		return "", fmt.Errorf("%w: %s", ErrKeyRange, d)
	}
	if d.Sign() > 0 {
		return fmt.Sprintf("3%03d%s", e, digits), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "1%03d", 999-e)
	for _, c := range []byte(digits) {
		b.WriteByte('9' - c + '0')
	}
	b.WriteByte('~')
	return b.String(), nil
}

// ParseKey reads a key made by Key.
func ParseKey(key string) (Decimal, error) {
	bad := fmt.Errorf("value: %q is not a number key: %w", key, ErrNotAValue)
	if key == "2" {
		return Decimal{}, nil
	}
	if len(key) < 5 || (key[0] != '1' && key[0] != '3') {
		return Decimal{}, bad
	}
	e, err := strconv.Atoi(key[1:4])
	if err != nil {
		return Decimal{}, bad
	}
	digits := key[4:]
	negative := key[0] == '1'
	if negative {
		d, ok := strings.CutSuffix(digits, "~")
		if !ok || d == "" {
			return Decimal{}, bad
		}
		b := []byte(d)
		for i, c := range b {
			b[i] = '9' - c + '0'
		}
		digits, e = string(b), 999-e
	}
	coef, ok := new(big.Int).SetString(digits, 10)
	if !ok || coef.Sign() <= 0 || digits[0] == '0' {
		return Decimal{}, bad
	}
	if negative {
		coef.Neg(coef)
	}
	return newDecimal(coef, e-keyBias-len(digits)), nil
}
