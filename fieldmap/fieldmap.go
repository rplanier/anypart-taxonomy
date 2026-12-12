// Package fieldmap turns a source's category and parameters into a category and field values,
// from a mapping table kept as data. Parameters no field takes come back as facts, as given.
package fieldmap

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/rplanier/anypart-taxonomy/value"

	"github.com/rplanier/anypart-taxonomy/category"
	"github.com/rplanier/anypart-taxonomy/numfield"
)

// Table maps one source's categories and parameters to categories and fields, by key.
type Table struct {
	// Parameters apply in every category, after the category's own.
	Parameters []Rule         `json:"parameters"`
	Categories []CategoryRule `json:"categories"`
}

// CategoryRule maps some of the source's categories to one category.
type CategoryRule struct {
	// Sources are the source's category IDs.
	Sources    []string `json:"sources"`
	Category   string   `json:"category"`
	Parameters []Rule   `json:"parameters"`
	// Fixed sets a field's value, by key, when no parameter set it.
	Fixed map[string]string `json:"fixed"`
}

// Rule maps a parameter, by its name, to a field. Values maps the parameter's text, in any case
// and spacing, to a value key where the field's own names do not match it. NoFact drops the
// parameter where no field reads it.
type Rule struct {
	Name   string            `json:"name"`
	Field  string            `json:"field"`
	Values map[string]string `json:"values"`
	NoFact bool              `json:"noFact"`
}

// Param is a parameter as the source gives it.
type Param struct {
	Name, Value string
}

// Field is a field in effect for the category.
type Field struct {
	ID            string
	Type          category.FieldType
	Unit          value.Unit
	EntryExponent int
	// DefaultUnit is the unit key a bare number is read in; it wins over EntryExponent.
	DefaultUnit string
	Symmetric   bool
	// Gauge reads wire gauge notation: 22, 22 AWG, 1/0.
	Gauge  bool
	Values []Choice
}

// Choice is a value of a choice field with every name it goes by.
type Choice struct {
	ID    string
	Names []string
}

// Keys turns the table's field and value keys into IDs.
type Keys struct {
	Field func(field string) string
	Value func(field, value string) string
}

// Value is a field's value: a choice's ID, or the text of a number or of a text field.
type Value struct {
	FieldID string
	ValueID *string
	Text    *string
	// From is the parameter it was read from; empty for a fixed value.
	From string
}

// Mapped is what the parameters say in the category's fields, and the rest as facts.
type Mapped struct {
	Values []Value
	Facts  []Param
}

// Category is the rule for the first of the source's category IDs that one lists. Give the IDs
// deepest first.
func (t Table) Category(sourceIDs []string) (CategoryRule, bool) {
	for _, id := range sourceIDs {
		for _, r := range t.Categories {
			if slices.Contains(r.Sources, id) {
				return r, true
			}
		}
	}
	return CategoryRule{}, false
}

// Facts are params as facts where no category takes them: all but those a rule keeps out of
// facts.
func (t Table) Facts(params []Param) []Param {
	rules := t.Parameters
	for _, c := range t.Categories {
		rules = slices.Concat(rules, c.Parameters)
	}
	out := []Param{}
	for _, p := range params {
		if !noFact(p.Name, rules) {
			out = append(out, p)
		}
	}
	return out
}

// Apply reads params into the fields of rule's category. A parameter with no value ("-" or
// blank) is left out entirely.
func (t Table) Apply(rule CategoryRule, params []Param, fields []Field, keys Keys) Mapped {
	byID := map[string]Field{}
	for _, f := range fields {
		byID[f.ID] = f
	}
	rules := slices.Concat(rule.Parameters, t.Parameters)
	out := Mapped{Values: []Value{}, Facts: []Param{}}
	set := map[string]bool{}
	for _, p := range params {
		raw := strings.TrimSpace(p.Value)
		if raw == "" || raw == "-" {
			continue
		}
		v, ok := read(p.Name, raw, rules, byID, set, keys)
		if !ok && noFact(p.Name, rules) {
			continue
		}
		if !ok {
			out.Facts = append(out.Facts, Param{Name: p.Name, Value: raw})
			continue
		}
		set[v.FieldID] = true
		out.Values = append(out.Values, v)
	}
	for _, fieldKey := range sortedKeys(rule.Fixed) {
		id := keys.Field(fieldKey)
		f, ok := byID[id]
		if !ok || set[id] {
			continue
		}
		valueID := keys.Value(fieldKey, rule.Fixed[fieldKey])
		if !slices.ContainsFunc(f.Values, func(c Choice) bool { return c.ID == valueID }) {
			continue
		}
		set[id] = true
		out.Values = append(out.Values, Value{FieldID: id, ValueID: &valueID})
	}
	return out
}

// read finds the first rule for the parameter whose field is in the category, unset, and reads
// the text.
func read(name, raw string, rules []Rule, fields map[string]Field, set map[string]bool, keys Keys) (Value, bool) {
	for _, r := range rules {
		if !strings.EqualFold(r.Name, name) {
			continue
		}
		id := keys.Field(r.Field)
		f, ok := fields[id]
		if !ok || set[id] {
			continue
		}
		if v, ok := readField(f, r, raw, keys); ok {
			v.From = name
			return v, true
		}
	}
	return Value{}, false
}

// FieldFor is the field the first rule for the parameter takes it into among fields, by key;
// false when no rule maps it to one of them.
func (t Table) FieldFor(rule CategoryRule, name string, fields []Field, keys Keys) (string, bool) {
	for _, r := range slices.Concat(rule.Parameters, t.Parameters) {
		if !strings.EqualFold(r.Name, name) {
			continue
		}
		id := keys.Field(r.Field)
		if slices.ContainsFunc(fields, func(f Field) bool { return f.ID == id }) {
			return id, true
		}
	}
	return "", false
}

// ReadInto reads one value of the parameter into field f as Apply would, by the rules that map
// the parameter to it; false when none reads it.
func (t Table) ReadInto(rule CategoryRule, name, raw string, f Field, keys Keys) (Value, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "-" {
		return Value{}, false
	}
	for _, r := range slices.Concat(rule.Parameters, t.Parameters) {
		if !strings.EqualFold(r.Name, name) || keys.Field(r.Field) != f.ID {
			continue
		}
		if v, ok := readField(f, r, raw, keys); ok {
			v.From = name
			return v, true
		}
	}
	return Value{}, false
}

func noFact(name string, rules []Rule) bool {
	return slices.ContainsFunc(rules, func(r Rule) bool { return r.NoFact && strings.EqualFold(r.Name, name) })
}

func readField(f Field, r Rule, raw string, keys Keys) (Value, bool) {
	switch f.Type {
	case category.Choice:
		for _, c := range candidates(raw) {
			k := squash(c)
			for from, to := range r.Values {
				if squash(from) == k {
					id := keys.Value(r.Field, to)
					if slices.ContainsFunc(f.Values, func(v Choice) bool { return v.ID == id }) {
						return Value{FieldID: f.ID, ValueID: &id}, true
					}
				}
			}
			for _, v := range f.Values {
				if slices.ContainsFunc(v.Names, func(n string) bool { return squash(n) == k }) {
					return Value{FieldID: f.ID, ValueID: &v.ID}, true
				}
			}
		}
	case category.Number:
		text := NumberText(raw)
		r, err := numfield.Read(text, value.US, numfield.Rule{Unit: f.Unit, DefaultUnit: f.DefaultUnit, EntryExponent: &f.EntryExponent, Symmetric: f.Symmetric, Gauge: f.Gauge})
		// A field with no unit takes no value written with one: "0.26 lbs" is no plain number.
		if err == nil && (f.Unit != value.Plain || r.Unit == value.Plain) {
			return Value{FieldID: f.ID, Text: &text}, true
		}
	case category.Text:
		return Value{FieldID: f.ID, Text: &raw}, true
	case category.Bool:
		text := raw
		for from, to := range r.Values {
			if squash(from) == squash(raw) {
				text = to
			}
		}
		if flag, ok := YesNo(text); ok {
			answer := map[bool]string{true: "yes", false: "no"}[flag]
			return Value{FieldID: f.ID, Text: &answer}, true
		}
	}
	return Value{}, false
}

// YesNo reads a yes or no answer: yes, y, true, 1 or x; no, n, false or 0.
func YesNo(text string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "yes", "y", "true", "1", "x":
		return true, true
	case "no", "n", "false", "0":
		return false, true
	}
	return false, false
}

var (
	parenthesized = regexp.MustCompile(`\s*\([^)]*\)`)
	inParens      = regexp.MustCompile(`\(([^)]*)\)`)
)

// NumberText is the number a parameter's text states, without the test conditions, notes in
// parentheses and other forms that follow it: "5.7A (Ta)" is 5.7A, "0.1W, 1/10W" is 0.1W and
// "26.5mOhm @ 5.7A, 10V" is 26.5mOhm.
func NumberText(raw string) string {
	t := atCondition.ReplaceAllString(raw, "")
	t = parenthesized.ReplaceAllString(t, "")
	t, _, _ = strings.Cut(t, ", ")
	t = trailingTolerance.ReplaceAllString(t, "$1")
	t = trailingNote.ReplaceAllString(t, "")
	t = strings.TrimSpace(t)
	// "100/130V" is two values sharing a unit, not a fraction; fractions in part values are
	// inch and watt fractions, over a power of two (1/4W, 3/16").
	if m := slashPair.FindStringSubmatch(t); m != nil && !powerOfTwo(m[2]) {
		t = m[1] + m[3]
	}
	return t
}

var (
	atCondition = regexp.MustCompile(`\s*@.*$`)
	// trailingTolerance is a ± after the value, as in -38dB ±1dB; the value stays.
	trailingTolerance = regexp.MustCompile(`(\S)\s+±\s*[0-9.].*$`)
	// trailingNote is a word after the value saying what kind it is: 0.157" Dia, 4.9GHz Center.
	trailingNote = regexp.MustCompile(`(?i)\s+(?:dia|diameter|center|centre|typ|typical|nom|nominal)\.?$`)
	slashPair    = regexp.MustCompile(`^([0-9.]+)/([0-9.]+)(\s*[^0-9./\s].*)?$`)
)

func powerOfTwo(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 2 && n <= 128 && n&(n-1) == 0
}

var (
	exposedPad  = regexp.MustCompile(`(?i)-EP$`)
	lightLength = regexp.MustCompile(`(?i)^([a-z][a-z0-9-]*\d)L$`)
)

// candidates are the ways a parameter's text may name a choice: whole, without its notes in
// parentheses, the notes themselves, each part of a list, and each of those without a package's
// -EP or trailing L.
func candidates(raw string) []string {
	out := []string{raw}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	add(parenthesized.ReplaceAllString(raw, ""))
	for _, m := range inParens.FindAllStringSubmatch(raw, -1) {
		add(m[1])
	}
	for _, part := range strings.Split(raw, ",") {
		add(part)
		add(parenthesized.ReplaceAllString(part, ""))
	}
	for _, c := range slices.Clone(out) {
		add(lightLength.ReplaceAllString(exposedPad.ReplaceAllString(c, ""), "$1"))
	}
	return out
}

// squash compares names in any case and spacing.
func squash(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
