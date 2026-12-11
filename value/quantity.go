package value

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// Quantity is an amount of stock in thousandths, exact or approximate.
type Quantity struct {
	Milli  int64
	Approx bool
}

// ErrNotAQuantity means the text does not read as an amount of stock.
var ErrNotAQuantity = errors.New("not a quantity")

// maxQuantityMilli keeps every amount exact in the browser, where numbers are float64.
const maxQuantityMilli = 1<<53 - 1

var quantityPattern = regexp.MustCompile(`^[0-9.,]+$`)

// ParseQuantity reads a count as typed: "250" is exact; "~250", "about 250" and "approx 250"
// are approximate; "none" and "none left" are exactly 0.
func ParseQuantity(text string, f NumberFormat) (Quantity, error) {
	q, ok := readQuantity(strings.ToLower(normalize(text)), f.separators())
	if !ok {
		return Quantity{}, fmt.Errorf("value: quantity %q: %w", text, ErrNotAQuantity)
	}
	return q, nil
}

func readQuantity(s string, sp separators) (Quantity, bool) {
	if s == "none" || s == "none left" {
		return Quantity{}, true
	}
	var q Quantity
	for _, marker := range []string{"~", "about ", "approx "} {
		if rest, ok := strings.CutPrefix(s, marker); ok {
			s, q.Approx = strings.Trim(rest, " "), true
			break
		}
	}
	if !quantityPattern.MatchString(s) {
		return Quantity{}, false
	}
	d, ok := readNumber(s, sp)
	if !ok {
		return Quantity{}, false
	}
	milli := d.shift(3)
	if milli.exp < 0 {
		return Quantity{}, false
	}
	n := milli.scaled(0)
	if n.Cmp(big.NewInt(maxQuantityMilli)) > 0 {
		return Quantity{}, false
	}
	q.Milli = n.Int64()
	return q, true
}
