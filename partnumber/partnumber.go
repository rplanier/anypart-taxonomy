// Package partnumber normalizes manufacturer part numbers and manufacturer names, so the same
// part typed, scanned or imported in different ways is one library entry.
package partnumber

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

//go:embed rules.json
var rulesJSON []byte

type rules struct {
	Packaging []struct {
		After  []string `json:"after"`
		Tokens []string `json:"tokens"`
	} `json:"packaging"`
	// SeriesPackaging are packaging codes a series ends its numbers with, without a separator:
	// Vishay's CRCW…ED and CRCW…EE are one resistor on two reel sizes.
	SeriesPackaging []struct {
		Prefix string   `json:"prefix"`
		Codes  []string `json:"codes"`
	} `json:"series_packaging"`
	CompanyWords     []string `json:"company_words"`
	MakerFillerWords []string `json:"maker_filler_words"`
}

var loaded = mustLoad()

func mustLoad() rules {
	var r rules
	if err := json.Unmarshal(rulesJSON, &r); err != nil {
		panic("partnumber: rules.json: " + err.Error())
	}
	return r
}

// Normalize is the number in capitals with only its letters and digits: "rc0603fr-0710kl" and
// "RC0603FR 0710KL" are both "RC0603FR0710KL".
func Normalize(number string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(number) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Base is the normalized number with its packaging suffixes removed, so reel, tape and bulk
// variants group under one part: "ADP3338AKCZ-3.3-REEL7" and "ADP3338AKCZ-3.3" share a base. A
// suffix counts only after a separator, as listed in rules.json.
func Base(number string) string {
	s := strings.TrimSpace(number)
	for {
		cut := strip(s)
		if cut == s || Normalize(cut) == "" {
			return stripSeries(Normalize(s))
		}
		s = cut
	}
}

// TypeNumber is the number a part's type is known by: a merchant's base product number when the
// manufacturer's number starts with it and it has at least five letters and digits, or when it is
// the manufacturer's number without its packaging suffixes; else the manufacturer's number. A
// short base such as AO44 for AO4407A names a family, not the part.
func TypeNumber(base, mpn string) string {
	base, mpn = strings.TrimSpace(base), strings.TrimSpace(mpn)
	nb := Normalize(base)
	switch {
	case mpn == "":
		return base
	case nb == "":
		return mpn
	case strings.HasPrefix(Normalize(mpn), nb) && len(nb) >= 5, nb == Base(mpn):
		return base
	}
	return mpn
}

func stripSeries(n string) string {
	for _, r := range loaded.SeriesPackaging {
		if !strings.HasPrefix(n, r.Prefix) {
			continue
		}
		for _, c := range r.Codes {
			if rest, ok := strings.CutSuffix(n, c); ok && len(rest) > len(r.Prefix) {
				return rest
			}
		}
	}
	return n
}

func strip(s string) string {
	upper := strings.ToUpper(s)
	for _, rule := range loaded.Packaging {
		for _, sep := range rule.After {
			i := strings.LastIndex(upper, sep)
			if i < 0 {
				continue
			}
			if slices.Contains(rule.Tokens, strings.TrimSpace(upper[i+len(sep):])) {
				return strings.TrimSpace(s[:i])
			}
		}
	}
	return s
}

// NormalizeManufacturer is a maker's name in lower case with only its letters and digits and
// without company words: "Texas Instruments, Inc." is "texasinstruments".
func NormalizeManufacturer(name string) string {
	return strings.Join(manufacturerWords(name), "")
}

// SameMaker reports whether two maker names read as one company, as merchants spell it
// differently: the distinctive words of one are all among the other's, so "Nexperia" and
// "Nexperia USA Inc.", or "Vishay Semiconductors" and "Vishay General Semiconductor - Diodes
// Division", are one maker, while "NXP" and "Nexperia" are not. Only a shared part number makes
// it evidence enough to treat them as one.
func SameMaker(a, b string) bool {
	x, y := distinctWords(a), distinctWords(b)
	if len(x) == 0 || len(y) == 0 {
		return false
	}
	if len(x) > len(y) {
		x, y = y, x
	}
	for w := range x {
		if _, ok := y[w]; !ok {
			return false
		}
	}
	return true
}

// ManufacturerCore is the maker's distinctive words in order, without company words or words
// such as USA, Semiconductor or Division that merchants add: "Nexperia USA Inc." is "nexperia".
// It is empty when every word is such a word.
func ManufacturerCore(name string) string {
	var out []string
	for _, w := range manufacturerWords(name) {
		if !slices.Contains(loaded.CompanyWords, w) && !slices.Contains(loaded.MakerFillerWords, w) {
			out = append(out, w)
		}
	}
	return strings.Join(out, "")
}

func distinctWords(name string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, w := range manufacturerWords(name) {
		if !slices.Contains(loaded.CompanyWords, w) && !slices.Contains(loaded.MakerFillerWords, w) {
			out[w] = struct{}{}
		}
	}
	return out
}

// ManufacturerSlug is the same words as NormalizeManufacturer joined with hyphens: "Vishay
// General Semiconductor - Diodes Division" is "vishay-general-semiconductor-diodes-division".
func ManufacturerSlug(name string) string {
	return strings.Join(manufacturerWords(name), "-")
}

func manufacturerWords(name string) []string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for len(words) > 1 && slices.Contains(loaded.CompanyWords, words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	return words
}
