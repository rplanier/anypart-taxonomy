package partnumber_test

import (
	"testing"

	"github.com/rplanier/anypart-taxonomy/partnumber"
)

func TestNormalizeIgnoresCaseAndSeparators(t *testing.T) {
	tests := []struct{ in, want string }{
		{"RC0603FR-0710KL", "RC0603FR0710KL"},
		{"rc0603fr 0710kl", "RC0603FR0710KL"},
		{" AMS1117-3.3 ", "AMS111733"},
		{"BC847B,215", "BC847B215"},
		{"--", ""},
	}
	for _, tt := range tests {
		if got := partnumber.Normalize(tt.in); got != tt.want {
			t.Errorf("Normalize(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestBaseGroupsPackagingVariants(t *testing.T) {
	tests := []struct{ in, want string }{
		{"ADP3338AKCZ-3.3-REEL7", "ADP3338AKCZ33"},
		{"ADP3338AKCZ-3.3", "ADP3338AKCZ33"},
		{"LT1761ES5-5#TRPBF", "LT1761ES55"},
		{"LT1761ES5-5#PBF", "LT1761ES55"},
		{"BC847B,215", "BC847B"},
		{"bc847b,235", "BC847B"},
		{"SN74HC595N/TR", "SN74HC595N"},
		{"XYZ-TR-PBF", "XYZ"},
		{"LM358DR", "LM358DR"},
		{"IRF540NPBF", "IRF540NPBF"},
		{"RC0603FR-0710KL", "RC0603FR0710KL"},
		{"CRCW040210K0FKED", "CRCW040210K0FK"},
		{"CRCW040210K0FKEE", "CRCW040210K0FK"},
		{"CRCWED", "CRCWED"},
		{"XCRCW10KED", "XCRCW10KED"},
		{"AMS1117-3.3", "AMS111733"},
		{"-TR", "TR"},
		{"1N4148,115", "1N4148"},
	}
	for _, tt := range tests {
		if got := partnumber.Base(tt.in); got != tt.want {
			t.Errorf("Base(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTypeNumberTakesTheBaseOnlyWhenItStandsForThePart(t *testing.T) {
	tests := []struct{ base, mpn, want string }{
		{"AO44", "AO4407A", "AO4407A"},
		{"BAT54", "BAT54W,115", "BAT54"},
		{"1N4148", "1N4148W-7-F", "1N4148"},
		{"MF52", "MF52A2103J3470", "MF52A2103J3470"},
		{"BC847B", "BC847B,215", "BC847B"},
		{"LM358", "LM358", "LM358"},
		{"TL07", "TL07", "TL07"},
		{"NE555P", "LM358DR", "LM358DR"},
		{"", "LM358DR", "LM358DR"},
		{"LM358", "", "LM358"},
	}
	for _, tt := range tests {
		if got := partnumber.TypeNumber(tt.base, tt.mpn); got != tt.want {
			t.Errorf("TypeNumber(%q, %q) = %q, want %q", tt.base, tt.mpn, got, tt.want)
		}
	}
}

func TestNormalizeManufacturerDropsCompanyWords(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Texas Instruments, Inc.", "texasinstruments"},
		{"texas instruments", "texasinstruments"},
		{"YAGEO", "yageo"},
		{"Vishay Dale", "vishaydale"},
		{"UNI-ROYAL", "uniroyal"},
		{"STMicroelectronics N.V.", "stmicroelectronicsnv"},
		{"Co", "co"},
		{"Diodes Incorporated", "diodes"},
	}
	for _, tt := range tests {
		if got := partnumber.NormalizeManufacturer(tt.in); got != tt.want {
			t.Errorf("NormalizeManufacturer(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestManufacturerSlugHyphenatesTheNormalizedWords(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Vishay General Semiconductor - Diodes Division", "vishay-general-semiconductor-diodes-division"},
		{"Alpha & Omega Semiconductor Inc.", "alpha-omega-semiconductor"},
		{"Texas Instruments, Inc.", "texas-instruments"},
		{"YAGEO", "yageo"},
		{"UNI-ROYAL", "uni-royal"},
		{"STMicroelectronics N.V.", "stmicroelectronics-n-v"},
		{"Co", "co"},
		{"  --  ", ""},
	}
	for _, tt := range tests {
		if got := partnumber.ManufacturerSlug(tt.in); got != tt.want {
			t.Errorf("ManufacturerSlug(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSameMaker(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"Nexperia", "Nexperia USA Inc.", true},
		{"Panjit", "Panjit International Inc.", true},
		{"MCC (Micro Commercial Components)", "Micro Commercial Components (MCC)", true},
		{"Vishay Semiconductors", "Vishay General Semiconductor - Diodes Division", true},
		{"Vishay Semiconductors", "Vishay / Siliconix", true},
		{"SEI Stackpole", "Stackpole Electronics Inc", true},
		{"LEM", "LEM USA Inc.", true},
		{"NXP Semiconductors", "Nexperia", false},
		{"onsemi", "STMicroelectronics", false},
		{"Rectron", "Diodes Incorporated", false},
		{"Comchip Technology", "onsemi", false},
		{"Inc.", "Nexperia", false},
	}
	for _, tt := range tests {
		if got := partnumber.SameMaker(tt.a, tt.b); got != tt.want {
			t.Errorf("SameMaker(%q, %q) = %v; want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestManufacturerCoreKeepsOnlyTheDistinctiveWords(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Nexperia USA Inc.", "nexperia"},
		{"Microchip Technology Inc.", "microchip"},
		{"Vishay General Semiconductor - Diodes Division", "vishaygeneraldiodes"},
		{"Semiconductor Components Industries", ""},
	}
	for _, tt := range tests {
		if got := partnumber.ManufacturerCore(tt.in); got != tt.want {
			t.Errorf("ManufacturerCore(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
