package maker_test

import (
	"testing"

	"github.com/rplanier/anypart-taxonomy/maker"
)

func TestFindNamesTheMakerAMerchantMeans(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Vishay Dale", "Vishay"},
		{"Vishay / Dale", "Vishay"},
		{"Vishay General Semiconductor - Diodes Division", "Vishay"},
		{"Vishay Intertechnology, Inc.", "Vishay"},
		{"Atmel", "Atmel"},
		{"Microchip Technology Inc.", "Microchip Technology"},
		{"Maxim Integrated", "Maxim Integrated"},
		{"Analog Devices Inc.", "Analog Devices"},
		{"Linear Technology/Analog Devices", ""},
		{"Texas Instruments, Inc.", "Texas Instruments"},
		{"TI", "Texas Instruments"},
		{"ON Semiconductor", "onsemi"},
		{"Nexperia USA Inc.", "Nexperia"},
		{"NXP USA Inc.", "NXP Semiconductors"},
		{"Würth Elektronik eiSos GmbH & Co. KG", "Würth Elektronik"},
		{"Wurth Elektronik", "Würth Elektronik"},
		{"TDK-Lambda Americas Inc", "TDK"},
		{"Murata Electronics", "Murata"},
		{"KEMET", "KEMET"},
		{"Some Garage Shop", ""},
		{"", ""},
	}
	for _, tt := range tests {
		got, ok := maker.Find(tt.in)
		if ok != (tt.want != "") || got.Name != tt.want {
			t.Errorf("Find(%q) = %q, %v; want %q", tt.in, got.Name, ok, tt.want)
		}
	}
}

func TestEveryMakerHasASlugAndFindsItself(t *testing.T) {
	ms := maker.All()
	if len(ms) == 0 {
		t.Fatal("no makers")
	}
	slugs := map[string]bool{}
	for _, m := range ms {
		if m.Slug == "" || slugs[m.Slug] {
			t.Errorf("%s: slug %q is empty or taken", m.Name, m.Slug)
		}
		slugs[m.Slug] = true
		for _, n := range append([]string{m.Name}, m.Aliases...) {
			if got, ok := maker.Find(n); !ok || got.Name != m.Name {
				t.Errorf("Find(%q) = %q, %v; want %s", n, got.Name, ok, m.Name)
			}
		}
	}
}
