package fieldmap_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/rplanier/anypart-taxonomy/category"
	"github.com/rplanier/anypart-taxonomy/fieldmap"
	"github.com/rplanier/anypart-taxonomy/value"
)

func TestNumberTextDropsConditionsNotesAndOtherForms(t *testing.T) {
	cases := []struct{ in, want string }{
		{"10 kOhms", "10 kOhms"},
		{"0.1W, 1/10W", "0.1W"},
		{"5.7A (Ta)", "5.7A"},
		{"26.5mOhm @ 5.7A, 10V", "26.5mOhm"},
		{"1.4W (Ta)", "1.4W"},
		{"±1%", "±1%"},
		{"100/130V", "100V"},
		{"10/15A", "10A"},
		{"1/4W", "1/4W"},
		{"3/16\"", "3/16\""},
		{"8.0W @ 300mm", "8.0W"},
		{"100mA@5V", "100mA"},
		{"-37dB ±1dB @ 94dB SPL", "-37dB"},
		{"-38db ±1dB", "-38db"},
		{"±5% RH", "±5% RH"},
		{"0.157\" Dia (4.00mm)", "0.157\""},
		{"4.9GHz Center", "4.9GHz"},
	}
	for _, c := range cases {
		if got := fieldmap.NumberText(c.in); got != c.want {
			t.Errorf("NumberText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

var keys = fieldmap.Keys{
	Field: func(f string) string { return "F:" + f },
	Value: func(f, v string) string { return "V:" + f + ":" + v },
}

var fields = []fieldmap.Field{
	{ID: "F:resistance", Type: category.Number, Unit: value.Ohm},
	{ID: "F:tolerance", Type: category.Number, Unit: value.Percent, Symmetric: true},
	{ID: "F:package", Type: category.Choice, Values: []fieldmap.Choice{
		{ID: "V:package:0603", Names: []string{"0603", "1608 metric"}},
		{ID: "V:package:sot-23", Names: []string{"SOT-23", "to-236"}},
	}},
	{ID: "F:composition", Type: category.Choice, Values: []fieldmap.Choice{{ID: "V:composition:thick-film", Names: []string{"Thick Film"}}}},
	{ID: "F:ceramic-type", Type: category.Choice, Values: []fieldmap.Choice{{ID: "V:ceramic-type:mlcc", Names: []string{"MLCC", "chip"}}}},
	{ID: "F:type-number", Type: category.Text},
}

func ptr(s string) *string { return &s }

func TestApplyReadsParametersIntoFields(t *testing.T) {
	table := fieldmap.Table{Parameters: []fieldmap.Rule{
		{Name: "Supplier Device Package", Field: "package", Values: map[string]string{"SOT-23-3": "sot-23"}},
		{Name: "Package / Case", Field: "package"},
		{Name: "Tolerance", Field: "tolerance"},
		{Name: "Base Product Number", Field: "type-number", NoFact: true},
	}}
	rule := fieldmap.CategoryRule{Category: "x", Parameters: []fieldmap.Rule{
		{Name: "Resistance", Field: "resistance"},
		{Name: "Composition", Field: "composition"},
		{Name: "Mounting Type", Field: "ceramic-type"},
		{Name: "Power (Watts)", Field: "power-rating"},
		{Name: "Series", Field: "type-number"},
	}, Fixed: map[string]string{"composition": "thick-film", "ceramic-type": "mlcc"}}
	cases := []struct {
		name   string
		params []fieldmap.Param
		want   fieldmap.Mapped
	}{
		{
			name:   "a number is kept as given without its conditions",
			params: []fieldmap.Param{{Name: "Resistance", Value: "10 kOhms @ 25°C"}, {Name: "Tolerance", Value: "±1%"}},
			want: fieldmap.Mapped{Values: []fieldmap.Value{
				{FieldID: "F:resistance", Text: ptr("10 kOhms"), From: "Resistance"},
				{FieldID: "F:tolerance", Text: ptr("±1%"), From: "Tolerance"},
				{FieldID: "F:ceramic-type", ValueID: ptr("V:ceramic-type:mlcc")},
				{FieldID: "F:composition", ValueID: ptr("V:composition:thick-film")},
			}, Facts: []fieldmap.Param{}},
		},
		{
			name:   "a choice matches a name in any case, before its notes or in a list",
			params: []fieldmap.Param{{Name: "Package / Case", Value: "0603 (1608 Metric)"}, {Name: "Composition", Value: "thick film"}, {Name: "Mounting Type", Value: "Surface Mount, MLCC"}},
			want: fieldmap.Mapped{Values: []fieldmap.Value{
				{FieldID: "F:package", ValueID: ptr("V:package:0603"), From: "Package / Case"},
				{FieldID: "F:composition", ValueID: ptr("V:composition:thick-film"), From: "Composition"},
				{FieldID: "F:ceramic-type", ValueID: ptr("V:ceramic-type:mlcc"), From: "Mounting Type"},
			}, Facts: []fieldmap.Param{}},
		},
		{
			name:   "the table's own values name a choice; the first parameter for a field wins",
			params: []fieldmap.Param{{Name: "Supplier Device Package", Value: "SOT-23-3"}, {Name: "Package / Case", Value: "TO-236-3, SC-59, SOT-23-3"}},
			want: fieldmap.Mapped{Values: []fieldmap.Value{
				{FieldID: "F:package", ValueID: ptr("V:package:sot-23"), From: "Supplier Device Package"},
				{FieldID: "F:ceramic-type", ValueID: ptr("V:ceramic-type:mlcc")},
				{FieldID: "F:composition", ValueID: ptr("V:composition:thick-film")},
			}, Facts: []fieldmap.Param{{Name: "Package / Case", Value: "TO-236-3, SC-59, SOT-23-3"}}},
		},
		{
			name: "what no field reads is a fact, and a blank or dash is dropped",
			params: []fieldmap.Param{
				{Name: "Resistance", Value: "lots"}, {Name: "Power (Watts)", Value: "0.1W"}, {Name: "Composition", Value: "Carbon"},
				{Name: "Features", Value: "-"}, {Name: "Ratings", Value: " "}, {Name: "Operating Temperature", Value: "-55°C ~ 155°C"},
			},
			want: fieldmap.Mapped{Values: []fieldmap.Value{
				{FieldID: "F:ceramic-type", ValueID: ptr("V:ceramic-type:mlcc")},
				{FieldID: "F:composition", ValueID: ptr("V:composition:thick-film")},
			}, Facts: []fieldmap.Param{
				{Name: "Resistance", Value: "lots"}, {Name: "Power (Watts)", Value: "0.1W"}, {Name: "Composition", Value: "Carbon"},
				{Name: "Operating Temperature", Value: "-55°C ~ 155°C"},
			}},
		},
		{
			name:   "a text field takes the text as given",
			params: []fieldmap.Param{{Name: "Series", Value: "RC_L"}},
			want: fieldmap.Mapped{Values: []fieldmap.Value{
				{FieldID: "F:type-number", Text: ptr("RC_L"), From: "Series"},
				{FieldID: "F:ceramic-type", ValueID: ptr("V:ceramic-type:mlcc")},
				{FieldID: "F:composition", ValueID: ptr("V:composition:thick-film")},
			}, Facts: []fieldmap.Param{}},
		},
		{
			name:   "a no-fact parameter fills its field",
			params: []fieldmap.Param{{Name: "Base Product Number", Value: "1N4148"}},
			want: fieldmap.Mapped{Values: []fieldmap.Value{
				{FieldID: "F:type-number", Text: ptr("1N4148"), From: "Base Product Number"},
				{FieldID: "F:ceramic-type", ValueID: ptr("V:ceramic-type:mlcc")},
				{FieldID: "F:composition", ValueID: ptr("V:composition:thick-film")},
			}, Facts: []fieldmap.Param{}},
		},
		{
			name:   "a no-fact parameter no field takes is dropped",
			params: []fieldmap.Param{{Name: "Series", Value: "RC_L"}, {Name: "Base Product Number", Value: "RC0603"}},
			want: fieldmap.Mapped{Values: []fieldmap.Value{
				{FieldID: "F:type-number", Text: ptr("RC_L"), From: "Series"},
				{FieldID: "F:ceramic-type", ValueID: ptr("V:ceramic-type:mlcc")},
				{FieldID: "F:composition", ValueID: ptr("V:composition:thick-film")},
			}, Facts: []fieldmap.Param{}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := table.Apply(rule, c.params, fields, keys)
			if diff := cmp.Diff(c.want, got); diff != "" {
				t.Errorf("Apply (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFactsLeaveOutNoFactParameters(t *testing.T) {
	table := fieldmap.Table{Categories: []fieldmap.CategoryRule{{Parameters: []fieldmap.Rule{{Name: "Base Product Number", Field: "type-number", NoFact: true}}}}}
	got := table.Facts([]fieldmap.Param{{Name: "Type", Value: "Starter"}, {Name: "base product number", Value: "KIT"}})
	if diff := cmp.Diff([]fieldmap.Param{{Name: "Type", Value: "Starter"}}, got); diff != "" {
		t.Errorf("Facts (-want +got):\n%s", diff)
	}
}

func TestCategoryTakesTheDeepestListedID(t *testing.T) {
	table := fieldmap.Table{Categories: []fieldmap.CategoryRule{
		{Sources: []string{"2"}, Category: "resistors"},
		{Sources: []string{"52", "53"}, Category: "fixed-resistors"},
	}}
	cases := []struct {
		ids  []string
		want string
		ok   bool
	}{
		{[]string{"52", "2"}, "fixed-resistors", true},
		{[]string{"99", "2"}, "resistors", true},
		{[]string{"99"}, "", false},
	}
	for _, c := range cases {
		r, ok := table.Category(c.ids)
		if ok != c.ok || r.Category != c.want {
			t.Errorf("Category(%v) = %q, %v; want %q, %v", c.ids, r.Category, ok, c.want, c.ok)
		}
	}
}

func TestAFieldWithoutAUnitTakesNoValueWrittenWithOne(t *testing.T) {
	plain := []fieldmap.Field{{ID: "F:count", Type: category.Number}}
	rule := fieldmap.CategoryRule{Category: "x", Parameters: []fieldmap.Rule{{Name: "Count", Field: "count"}, {Name: "Weight", Field: "count"}}}
	got := fieldmap.Table{}.Apply(rule, []fieldmap.Param{{Name: "Count", Value: "12"}, {Name: "Weight", Value: "0.26 lbs"}}, plain, keys)
	if len(got.Values) != 1 || *got.Values[0].Text != "12" {
		t.Errorf("values = %+v; want only the plain count", got.Values)
	}
	if len(got.Facts) != 1 || got.Facts[0].Value != "0.26 lbs" {
		t.Errorf("facts = %+v; want the weight kept as given", got.Facts)
	}
}

func TestAYesNoFieldReadsTheMerchantsAnswer(t *testing.T) {
	flags := []fieldmap.Field{{ID: "F:center-tap", Type: category.Bool}, {ID: "F:isolated", Type: category.Bool}}
	rule := fieldmap.CategoryRule{Category: "x", Parameters: []fieldmap.Rule{
		{Name: "Center Tap", Field: "center-tap"},
		{Name: "Isolation", Field: "isolated", Values: map[string]string{"Isolated": "yes", "Non-Isolated": "no"}},
	}}
	got := fieldmap.Table{}.Apply(rule, []fieldmap.Param{{Name: "Center Tap", Value: "Yes"}, {Name: "Isolation", Value: "Non-Isolated"}}, flags, keys)
	want := map[string]string{"F:center-tap": "yes", "F:isolated": "no"}
	if len(got.Values) != 2 {
		t.Fatalf("values = %+v; want both answers", got.Values)
	}
	for _, v := range got.Values {
		if v.Text == nil || *v.Text != want[v.FieldID] {
			t.Errorf("%s = %v; want %s", v.FieldID, v.Text, want[v.FieldID])
		}
	}
}

func TestApplyReadsPackageSpellings(t *testing.T) {
	pkg := []fieldmap.Field{{ID: "F:package", Type: category.Choice, Values: []fieldmap.Choice{
		{ID: "V:package:0603", Names: []string{"0603"}},
		{ID: "V:package:sot-23", Names: []string{"SOT-23"}},
		{ID: "V:package:soic-14", Names: []string{"SOIC-14", "sop-14"}},
		{ID: "V:package:tssop-14", Names: []string{"TSSOP-14"}},
		{ID: "V:package:dfn-6", Names: []string{"DFN-6"}},
		{ID: "V:package:dfn-10", Names: []string{"DFN-10"}},
		{ID: "V:package:msop-10", Names: []string{"MSOP-10"}},
		{ID: "V:package:lqfp-80", Names: []string{"LQFP-80"}},
	}}}
	table := fieldmap.Table{Parameters: []fieldmap.Rule{{Name: "Package", Field: "package", Values: map[string]string{"SOT-23-3L": "sot-23"}}}}
	cases := []struct{ in, want string }{
		{"SOP-14L", "soic-14"},
		{"sop-14l", "soic-14"},
		{"TSSOP-14L", "tssop-14"},
		{"MSOP-10L", "msop-10"},
		{"DFN-6L(2x2)", "dfn-6"},
		{"LQFP-80(12x12)", "lqfp-80"},
		{"DFN-10-EP(3x3)", "dfn-10"},
		{"DFN-10L-EP(3x3)", "dfn-10"},
		{"SOT-23-3L", "sot-23"},
		{"SOT-23", "sot-23"},
		{"0603", "0603"},
		{"SOP-14", "soic-14"},
		{"DSO-8", ""},
		{"SOP-20L", ""},
		{"2L", ""},
		{"L", ""},
		{"插件", ""},
		{"SMD,6x6mm", ""},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got := table.Apply(fieldmap.CategoryRule{}, []fieldmap.Param{{Name: "Package", Value: c.in}}, pkg, keys)
			want := fieldmap.Mapped{Values: []fieldmap.Value{}, Facts: []fieldmap.Param{{Name: "Package", Value: c.in}}}
			if c.want != "" {
				want = fieldmap.Mapped{Values: []fieldmap.Value{{FieldID: "F:package", ValueID: ptr("V:package:" + c.want), From: "Package"}}, Facts: []fieldmap.Param{}}
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("Apply (-want +got):\n%s", diff)
			}
		})
	}
}
