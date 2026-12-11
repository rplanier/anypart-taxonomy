package value_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rplanier/anypart-taxonomy/value"
)

func TestKeysRoundTripExactly(t *testing.T) {
	for _, s := range []string{"0", "1", "-1", "4700", "0.0000001", "-0.0000001", "0.000000000001", "123456789012345678901234567890.123456789", "-40", "10", "100", "0.1", "-0.12", "-0.123"} {
		d, err := value.ParseDecimal(s)
		if err != nil {
			t.Fatal(err)
		}
		key, err := d.Key()
		if err != nil {
			t.Fatalf("Key(%s): %v", s, err)
		}
		back, err := value.ParseKey(key)
		if err != nil {
			t.Fatalf("ParseKey(%q) of %s: %v", key, s, err)
		}
		if back.Cmp(d) != 0 || back.String() != d.String() {
			t.Errorf("ParseKey(Key(%s) = %q) = %s", s, key, back)
		}
	}
}

func TestKeysSortAsTheNumbersDo(t *testing.T) {
	texts := []string{"-1000", "-999.9", "-10", "-1.5", "-1", "-0.123", "-0.12", "-0.1", "-0.000001", "0", "0.000000000001", "0.0000001", "0.1", "0.12", "0.123", "1", "1.5", "9.99", "10", "100", "4700", "1000000"}
	var keys []string
	for _, s := range texts {
		d, err := value.ParseDecimal(s)
		if err != nil {
			t.Fatal(err)
		}
		k, err := d.Key()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	if !slices.IsSorted(keys) {
		t.Errorf("keys of ascending numbers are not in byte order: %q", keys)
	}
	if len(keys) != len(texts) {
		t.Fatal("compared no keys")
	}
}

func TestKeyRefusesNumbersOutOfRange(t *testing.T) {
	d, err := value.ParseDecimal("1" + strings.Repeat("0", 520))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Key(); !errors.Is(err, value.ErrKeyRange) {
		t.Errorf("Key(1e520) error = %v, want ErrKeyRange", err)
	}
}

func TestParseKeyRefusesWhatKeyNeverMakes(t *testing.T) {
	for _, k := range []string{"", "3", "4500123", "3500", "3500012", "1499876", "1abc9~", "3x001"} {
		if _, err := value.ParseKey(k); err == nil {
			t.Errorf("ParseKey(%q) succeeded, want an error", k)
		}
	}
}
