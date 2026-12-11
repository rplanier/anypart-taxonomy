package value_test

import (
	"testing"

	"github.com/rplanier/anypart-taxonomy/value"
)

func TestUnitsConvertToTheirBaseAndBack(t *testing.T) {
	tests := []struct {
		in, unit, base string
		baseUnit       value.Unit
	}{
		{"77", "fahrenheit", "25", "celsius"},
		{"0", "kelvin", "-273.15", "celsius"},
		{"9", "fahrenheit_difference", "5", "celsius_difference"},
		{"12", "inch", "0.3048", "metre"},
		{"1", "mil", "0.0000254", "metre"},
		{"16", "ounce", "453.59237", "gram"},
		{"4700", "ohm", "4700", "ohm"},
	}
	for _, tt := range tests {
		d, err := value.ParseDecimal(tt.in)
		if err != nil {
			t.Fatal(err)
		}
		got, u, err := value.ToBase(d, tt.unit)
		if err != nil || got.String() != tt.base || u != tt.baseUnit {
			t.Errorf("ToBase(%s %s) = %s %s, %v; want %s %s", tt.in, tt.unit, got, u, err, tt.base, tt.baseUnit)
		}
		back, err := value.FromBase(got, tt.unit)
		if err != nil || back.Cmp(d) != 0 {
			t.Errorf("FromBase(%s, %s) = %s, %v; want %s", got, tt.unit, back, err, tt.in)
		}
	}
	if _, _, err := value.ToBase(value.Decimal{}, "furlong"); err == nil {
		t.Error("ToBase of an unknown unit succeeded")
	}
}

func TestEveryMeasureStartsWithItsBaseUnit(t *testing.T) {
	ms := value.Measures()
	if len(ms) == 0 {
		t.Fatal("no measures")
	}
	for _, m := range ms {
		if string(m.Base) != m.Units[0].Key {
			t.Errorf("measure %s: first unit %s, base %s", m.Key, m.Units[0].Key, m.Base)
		}
		if got, ok := value.MeasureOf(m.Base); !ok || got.Key != m.Key {
			t.Errorf("MeasureOf(%s) = %v, %v", m.Base, got.Key, ok)
		}
	}
}
