package numfield_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/rplanier/anypart-taxonomy/numfield"
	"github.com/rplanier/anypart-taxonomy/value"
)

func exp(n int) *int { return &n }

func typ(r value.Reading) string {
	if r.Typ != nil {
		return r.Typ.String()
	}
	if r.Min != nil && r.Max != nil {
		return r.Min.String() + "–" + r.Max.String()
	}
	return ""
}

func TestReadTakesABareNumberInTheDefaultUnit(t *testing.T) {
	tests := []struct {
		name, text string
		rule       numfield.Rule
		want       string
	}{
		{"millimetres", "12", numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, "0.012"},
		{"inches", "3/4", numfield.Rule{Unit: value.Metre, DefaultUnit: "inch"}, "0.01905"},
		{"a unit written wins over the default", "12 cm", numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, "0.12"},
		{"inches written in a millimetre field", `3/4"`, numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, "0.01905"},
		{"the entry exponent when there is no default unit", "12", numfield.Rule{Unit: value.Metre, EntryExponent: exp(-3)}, "0.012"},
		{"a bare number without either is in the base unit", "12", numfield.Rule{Unit: value.Metre}, "12"},
		{"bits in a byte field", "64", numfield.Rule{Unit: "byte", DefaultUnit: "bit"}, "8"},
		{"a range", "10-20", numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, "0.01–0.02"},
		{"a plain number", "8", numfield.Rule{}, "8"},
		{"a letter after the number is a unit, not a magnitude", "3470K", numfield.Rule{Unit: "celsius_difference", DefaultUnit: "kelvin_difference"}, "3470"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := numfield.Read(tt.text, value.US, tt.rule)
			if err != nil {
				t.Fatalf("Read(%q): %v", tt.text, err)
			}
			if got := typ(r); got != tt.want {
				t.Errorf("Read(%q) = %s, want %s", tt.text, got, tt.want)
			}
			if r.Unit != tt.rule.Unit {
				t.Errorf("Read(%q) unit = %q, want %q", tt.text, r.Unit, tt.rule.Unit)
			}
		})
	}
}

func TestReadKeepsASymmetricToleranceAroundTheDefaultUnit(t *testing.T) {
	r, err := numfield.Read("5", value.US, numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre", Symmetric: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Min == nil || r.Max == nil || r.Min.String() != "-0.005" || r.Max.String() != "0.005" {
		t.Errorf("Read(5) = %+v, want ±0.005 m", r)
	}
}

func TestShowKeepsTheWordingAValueWasWrittenIn(t *testing.T) {
	tests := []struct {
		name    string
		written *string
		rule    numfield.Rule
		want    string
	}{
		{"a fraction of an inch", new(`3/4″`), numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, `3/4″`},
		{"a fraction of a watt", new("1/4W"), numfield.Rule{Unit: value.Watt}, "1/4 W"},
		{"a unit letter is not given the default unit again", new("3470K"), numfield.Rule{Unit: "celsius_difference", DefaultUnit: "kelvin_difference"}, "3470 K"},
		{"a unit letter is kept without a default unit too", new("3470K"), numfield.Rule{Unit: "celsius_difference"}, "3470 K"},
		{"a bare number takes the default unit", new("12"), numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, "12 mm"},
		{"a bare number of a plain field", new("12"), numfield.Rule{}, "12"},
		{"a bare number without a default unit", new("12"), numfield.Rule{Unit: value.Metre, EntryExponent: exp(-3)}, "12 mm"},
		{"a value nobody typed", nil, numfield.Rule{Unit: value.Metre, DefaultUnit: "inch"}, "0.5 in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := tt.written
			var r value.Reading
			var err error
			if text != nil {
				r, err = numfield.Read(*text, value.US, tt.rule)
			} else {
				r, err = numfield.Read("0.5 in", value.US, tt.rule)
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := numfield.Show(tt.written, r, value.US, tt.rule); got != tt.want {
				t.Errorf("Show = %q, want %q", got, tt.want)
			}
		})
	}
}

// shownAsTyped are the numbers Show reformatted while they had no unit, which now show as typed.
var shownAsTyped = map[string]string{"the wording kept": "0.0047 µF"}

// A number written with its unit reads as it did and shows as it did, or as typed.
func TestWrittenGivesABareNumberItsUnit(t *testing.T) {
	tests := []struct {
		name, text string
		rule       numfield.Rule
		want       string
	}{
		{"the default unit", "0.4", numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, "0.4 mm"},
		{"the power of ten the field sets", "12", numfield.Rule{Unit: value.Metre, EntryExponent: exp(-3)}, "12 mm"},
		{"the base unit", "10", numfield.Rule{Unit: value.Ohm}, "10 Ω"},
		{"a tolerance", "1", numfield.Rule{Unit: value.Percent, Symmetric: true}, "±1%"},
		{"a unit already typed", "3/4in", numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, "3/4in"},
		{"a prefix already typed", "4k7", numfield.Rule{Unit: value.Ohm}, "4k7"},
		{"text that does not read", "about 5", numfield.Rule{Unit: value.Volt}, "about 5"},
		{"a plain number", "12", numfield.Rule{}, "12"},
		{"a gauge", "22", numfield.Rule{Gauge: true}, "22"},
		{"spaces trimmed", " 5 ", numfield.Rule{Unit: value.Volt}, "5 V"},
		{"the wording kept", "0.0047", numfield.Rule{Unit: value.Farad, EntryExponent: exp(-6)}, "0.0047 µF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := numfield.Written(tt.text, value.US, tt.rule)
			if got != tt.want {
				t.Errorf("Written(%q) = %q, want %q", tt.text, got, tt.want)
			}
			before, err := numfield.Read(tt.text, value.US, tt.rule)
			if err != nil {
				return
			}
			after, err := numfield.Read(got, value.US, tt.rule)
			if err != nil || after.Format(value.US) != before.Format(value.US) {
				t.Errorf("Read(%q) = %v, %v; want %s as before", got, after.Format(value.US), err, before.Format(value.US))
			}
			want, typed := shownAsTyped[tt.name]
			if !typed {
				want = numfield.Show(new(tt.text), before, value.US, tt.rule)
			}
			if now := numfield.Show(new(got), after, value.US, tt.rule); now != want {
				t.Errorf("Show(%q) = %q, want %q", got, now, want)
			}
		})
	}
}

func TestExtractReadsTheNumberALabelStartsWith(t *testing.T) {
	tests := []struct {
		label    string
		rule     numfield.Rule
		wantText string
		wantTyp  string
		wantOK   bool
	}{
		{"2 mm Shaft", numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, "2 mm", "0.002", true},
		{`1/8" Shaft`, numfield.Rule{Unit: value.Metre, DefaultUnit: "millimetre"}, `1/8"`, "0.003175", true},
		{"3.3–5 V Logic", numfield.Rule{Unit: value.Volt}, "3.3–5 V", "3.3–5", true},
		{"700KV", numfield.Rule{Unit: "rpm_per_volt"}, "700KV", "700", true},
		{"8-Bit", numfield.Rule{}, "8", "8", true},
		{"8T", numfield.Rule{}, "8", "8", true},
		{"12 PPR", numfield.Rule{}, "12", "12", true},
		{"1/16", numfield.Rule{}, "1/16", "0.0625", true},
		{"32–28 AWG", numfield.Rule{}, "32–28", "28–32", true},
		{"B3380", numfield.Rule{Unit: "celsius"}, "", "", false},
		{"Single", numfield.Rule{}, "", "", false},
		{"Full Step", numfield.Rule{}, "", "", false},
		{"64 B", numfield.Rule{Unit: "byte", DefaultUnit: "bit"}, "64 B", "64", true},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			r, text, ok := numfield.Extract(tt.label, value.US, tt.rule)
			if ok != tt.wantOK {
				t.Fatalf("Extract(%q) ok = %v, want %v", tt.label, ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if diff := cmp.Diff([]string{tt.wantText, tt.wantTyp}, []string{text, typ(r)}); diff != "" {
				t.Errorf("Extract(%q) text and number (-want +got):\n%s", tt.label, diff)
			}
		})
	}
}

func TestReadTakesWireGaugeNotation(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{"22", "22"},
		{"22 AWG", "22"},
		{"22awg", "22"},
		{"#22", "22"},
		{"1/0", "0"},
		{"2/0 AWG", "-1"},
		{"3/0", "-2"},
		{"4/0", "-3"},
		{"0000", "-3"},
		{"00", "-1"},
		{"0", "0"},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			r, err := numfield.Read(tt.text, value.US, numfield.Rule{Gauge: true})
			if err != nil {
				t.Fatalf("Read(%q) = %v", tt.text, err)
			}
			if diff := cmp.Diff(tt.want, typ(r)); diff != "" {
				t.Errorf("Read(%q) (-want +got):\n%s", tt.text, diff)
			}
		})
	}
	for _, tt := range []struct{ text, min, max string }{
		{"22-28 AWG", "22", "28"},
		{"28-22 AWG", "22", "28"},
		{"1/0-14 AWG", "0", "14"},
		{"20 ~ 24", "20", "24"},
	} {
		r, err := numfield.Read(tt.text, value.US, numfield.Rule{Gauge: true})
		if err != nil || r.Min == nil || r.Max == nil || r.Min.String() != tt.min || r.Max.String() != tt.max {
			t.Errorf("Read(%q) = %+v, %v; want %s to %s", tt.text, r, err, tt.min, tt.max)
		}
	}
	if _, err := numfield.Read("5/0", value.US, numfield.Rule{Gauge: true}); err == nil {
		t.Error("Read(5/0) = nil error, want an aught size beyond 4/0 refused")
	}
	if numfield.MarkedGauge("22") || !numfield.MarkedGauge("22 AWG") || !numfield.MarkedGauge("2/0") {
		t.Error("MarkedGauge: a bare number is not marked; AWG and aught sizes are")
	}
}

func TestReadTakesACountWithTheWordAfterIt(t *testing.T) {
	for _, tt := range []struct {
		text string
		want string
	}{
		{"40P", "40"},
		{"40 pins", "40"},
		{"8 Positions", "8"},
		{"2x20P", "40"},
		{"1x7P", "7"},
		{"12", "12"},
		{"10k", "10000"},
		{"Four channels", "4"},
		{"Single-channel", "1"},
		{"1-Channel", "1"},
		{"Dual", ""},
		{"32 Bit", "32"},
		{"65536bit", "65536"},
		{"1,000,000 cycles", "1000000"},
		{"100,000 Cycles", "100000"},
	} {
		if tt.want == "" {
			if r, err := numfield.Read(tt.text, value.US, numfield.Rule{}); err == nil {
				t.Errorf("Read(%q) = %v, want no value", tt.text, r.Typ)
			}
			continue
		}
		r, err := numfield.Read(tt.text, value.US, numfield.Rule{})
		if err != nil || r.Typ == nil || r.Typ.String() != tt.want {
			t.Errorf("Read(%q) = %v, %v; want %s", tt.text, r.Typ, err, tt.want)
		}
	}
	for _, text := range []string{"40n", "3 m", "5u"} {
		if r, err := numfield.Read(text, value.US, numfield.Rule{}); err == nil {
			t.Errorf("Read(%q) = %v, want no value: a field without a unit takes no fractional prefix", text, r.Typ)
		}
	}
}
