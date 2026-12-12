package value_test

import (
	"testing"

	"github.com/rplanier/anypart-taxonomy/value"
)

func TestTidyWritesTheUnitTheStandardWay(t *testing.T) {
	for _, c := range loadCases(t).Tidy {
		t.Run(c.Input, func(t *testing.T) {
			if got := value.Tidy(c.Input, c.Unit); got != c.Output {
				t.Errorf("Tidy(%q, %q) = %q, want %q", c.Input, c.Unit, got, c.Output)
			}
		})
	}
}
