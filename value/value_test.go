package value_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/rplanier/anypart-taxonomy/value"
)

type cases struct {
	Tidy []struct {
		Input  string     `json:"input"`
		Unit   value.Unit `json:"unit"`
		Output string     `json:"output"`
	} `json:"tidy"`
	Parse []struct {
		Input        string             `json:"input"`
		Unit         value.Unit         `json:"unit"`
		Format       value.NumberFormat `json:"format"`
		BareExponent int                `json:"bare_exponent"`
		Symmetric    bool               `json:"symmetric"`
		Typ          *string            `json:"typ"`
		Min          *string            `json:"min"`
		Max          *string            `json:"max"`
		Tolerance    *string            `json:"tolerance"`
		ReadUnit     value.Unit         `json:"read_unit"`
		Readback     string             `json:"readback"`
		Error        string             `json:"error"`
	} `json:"parse"`
	Format []struct {
		Number string             `json:"number"`
		Unit   value.Unit         `json:"unit"`
		Format value.NumberFormat `json:"format"`
		Want   string             `json:"want"`
	} `json:"format"`
	Quantity []struct {
		Input  string             `json:"input"`
		Format value.NumberFormat `json:"format"`
		Milli  int64              `json:"milli"`
		Approx bool               `json:"approx"`
		Error  string             `json:"error"`
	} `json:"quantity"`
}

func loadCases(t *testing.T) cases {
	t.Helper()
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var c cases
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Parse) == 0 || len(c.Format) == 0 || len(c.Quantity) == 0 || len(c.Tidy) == 0 {
		t.Fatal("cases.json has an empty section")
	}
	return c
}

func format(f value.NumberFormat) value.NumberFormat {
	if f == "" {
		return value.US
	}
	return f
}

func text(d *value.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.String()
	return &s
}

func errorName(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, value.ErrNotAValue):
		return "not_a_value"
	case errors.Is(err, value.ErrUnitMismatch):
		return "unit_mismatch"
	case errors.Is(err, value.ErrNotAQuantity):
		return "not_a_quantity"
	}
	return err.Error()
}

type reading struct {
	Typ, Min, Max, Tolerance *string
	Unit                     value.Unit
	Readback                 string
}

func TestParseReadsEveryCase(t *testing.T) {
	for _, c := range loadCases(t).Parse {
		t.Run(fmt.Sprintf("%s/%s/%s/%d/%t", c.Input, c.Unit, format(c.Format), c.BareExponent, c.Symmetric), func(t *testing.T) {
			f := format(c.Format)
			r, err := value.Parse(c.Input, value.Options{Unit: c.Unit, Format: f, BareExponent: c.BareExponent, Symmetric: c.Symmetric})
			if got := errorName(err); got != c.Error {
				t.Fatalf("Parse(%q) error = %q, want %q", c.Input, got, c.Error)
			}
			if err != nil {
				return
			}
			got := reading{text(r.Typ), text(r.Min), text(r.Max), text(r.Tolerance), r.Unit, r.Format(f)}
			want := reading{c.Typ, c.Min, c.Max, c.Tolerance, c.ReadUnit, c.Readback}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Parse(%q) mismatch (-want +got):\n%s", c.Input, diff)
			}
		})
	}
}

func TestReadbackParsesBackToTheSameReading(t *testing.T) {
	checked := 0
	for _, c := range loadCases(t).Parse {
		if c.Error != "" {
			continue
		}
		f := format(c.Format)
		r, err := value.Parse(c.Input, value.Options{Unit: c.Unit, Format: f, BareExponent: c.BareExponent, Symmetric: c.Symmetric})
		if err != nil {
			t.Fatalf("Parse(%q) = %v", c.Input, err)
		}
		back, err := value.Parse(r.Format(f), value.Options{Unit: r.Unit, Format: f, BareExponent: c.BareExponent, Symmetric: c.Symmetric})
		if err != nil {
			t.Errorf("Parse(readback %q of %q) = %v", r.Format(f), c.Input, err)
			continue
		}
		want := reading{text(r.Typ), text(r.Min), text(r.Max), text(r.Tolerance), r.Unit, ""}
		got := reading{text(back.Typ), text(back.Min), text(back.Max), text(back.Tolerance), back.Unit, ""}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("readback %q of %q reads differently (-want +got):\n%s", r.Format(f), c.Input, diff)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no readbacks checked")
	}
}

func TestFormatRendersEveryCase(t *testing.T) {
	for _, c := range loadCases(t).Format {
		t.Run(fmt.Sprintf("%s/%s/%s", c.Number, c.Unit, format(c.Format)), func(t *testing.T) {
			d, err := value.ParseDecimal(c.Number)
			if err != nil {
				t.Fatal(err)
			}
			if got := value.Format(d, c.Unit, format(c.Format)); got != c.Want {
				t.Errorf("Format(%s, %q, %q) = %q, want %q", c.Number, c.Unit, format(c.Format), got, c.Want)
			}
		})
	}
}

func TestParseQuantityReadsEveryCase(t *testing.T) {
	for _, c := range loadCases(t).Quantity {
		t.Run(fmt.Sprintf("%s/%s", c.Input, format(c.Format)), func(t *testing.T) {
			q, err := value.ParseQuantity(c.Input, format(c.Format))
			if got := errorName(err); got != c.Error {
				t.Fatalf("ParseQuantity(%q) error = %q, want %q", c.Input, got, c.Error)
			}
			if want := (value.Quantity{Milli: c.Milli, Approx: c.Approx}); q != want {
				t.Errorf("ParseQuantity(%q) = %+v, want %+v", c.Input, q, want)
			}
		})
	}
}

func TestEqualValuesCompareEqualWhateverTheSpelling(t *testing.T) {
	spellings := []string{"100n", "0.1u", "100nF", "0.1µF", ".1u", "100e-9", "0.0000001"}
	first, err := value.Parse(spellings[0], value.Options{Unit: value.Farad})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range spellings[1:] {
		r, err := value.Parse(s, value.Options{Unit: value.Farad})
		if err != nil {
			t.Fatalf("Parse(%q) = %v", s, err)
		}
		if r.Typ.Cmp(*first.Typ) != 0 {
			t.Errorf("Parse(%q) = %s, want equal to %s", s, r.Typ, first.Typ)
		}
	}
}

func TestParseRefusesAnUnknownUnit(t *testing.T) {
	if _, err := value.Parse("4.7", value.Options{Unit: "meter"}); err == nil {
		t.Error(`Parse("4.7", unit "meter") succeeded, want an error`)
	}
}

func TestParseDecimalAcceptsOnlyPlainDecimals(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"4700", "4700", true},
		{"-0.50", "-0.5", true},
		{"0.0000001", "0.0000001", true},
		{"000", "0", true},
		{"1e3", "", false},
		{".5", "", false},
		{"1,5", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		d, err := value.ParseDecimal(tt.in)
		if (err == nil) != tt.ok {
			t.Errorf("ParseDecimal(%q) error = %v, want ok %v", tt.in, err, tt.ok)
			continue
		}
		if tt.ok && d.String() != tt.want {
			t.Errorf("ParseDecimal(%q) = %s, want %s", tt.in, d, tt.want)
		}
	}
}

func TestPlausibleReadingsAreWherePartsAreMade(t *testing.T) {
	tests := []struct {
		text string
		unit value.Unit
		want bool
	}{
		{"10k", value.Ohm, true},
		{"1m", value.Ohm, true},
		{"0R", value.Ohm, true},
		{"100n", value.Ohm, false},
		{"100u", value.Ohm, false},
		{"100n", value.Farad, true},
		{"300", value.Farad, true},
		{"4k7", value.Farad, false},
		{"10k", value.Farad, false},
		{"10k", value.Percent, false},
		{"±1%", value.Percent, true},
		{"10k", value.Metre, false},
		{"12m", value.Metre, true},
		{"4.7k", value.Plain, true},
	}
	for _, tt := range tests {
		t.Run(tt.text+" "+string(tt.unit), func(t *testing.T) {
			r, err := value.Parse(tt.text, value.Options{Unit: tt.unit})
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Plausible(); got != tt.want {
				t.Errorf("Plausible(%s in %s) = %v, want %v", tt.text, tt.unit, got, tt.want)
			}
		})
	}
}

func TestAnAllCapitalsMReadsAsMilliWhenMegaMakesNoSense(t *testing.T) {
	tests := []struct {
		text string
		unit value.Unit
		want string
	}{
		{"200MA", value.Ampere, "200 mA"},
		{"250MW", value.Watt, "250 mW"},
		{"16MHZ", value.Hertz, "16 MHz"},
		{"4.7M", value.Ohm, "4.7 MΩ"},
		{"200mA", value.Ampere, "200 mA"},
	}
	for _, tt := range tests {
		r, err := value.Parse(tt.text, value.Options{Unit: tt.unit})
		if err != nil {
			t.Fatalf("%s: %v", tt.text, err)
		}
		if got := r.Format(value.US); got != tt.want {
			t.Errorf("%s = %s, want %s", tt.text, got, tt.want)
		}
	}
}
