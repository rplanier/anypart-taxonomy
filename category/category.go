// Package category loads AnyPart's starter categories and fields from the embedded data files and
// checks that they agree with each other and with the measures.
package category

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	taxonomy "github.com/rplanier/anypart-taxonomy"
	"github.com/rplanier/anypart-taxonomy/value"
)

// MaxDepth is how deep the tree goes: top level, group, subgroup, leaf.
const MaxDepth = 4

// FieldType is how a field's values are entered and kept.
type FieldType string

// The types of field.
const (
	Choice   FieldType = "choice"
	Number   FieldType = "number"
	Text     FieldType = "text"
	Bool     FieldType = "bool"
	Composed FieldType = "composed"
)

// Set is every category file, the field definitions and the shared lists of choices.
type Set struct {
	FieldsVersion int
	Fields        []Field
	ListsVersion  int
	Lists         []List
	Tops          []Top
}

// List is a set of choices that several fields share; a field names it in List and takes its
// entries as its values when loaded.
type List struct {
	Key     string  `json:"key"`
	Name    string  `json:"name"`
	Entries []Value `json:"entries"`
}

// Top is one top-level category file.
type Top struct {
	Version  int               `json:"version"`
	Position int               `json:"position"`
	Renamed  map[string]string `json:"renamed,omitempty"`
	Category Category          `json:"category"`
}

// Category is one category of the tree, with the fields it links and its children.
type Category struct {
	Key          string     `json:"key"`
	Name         string     `json:"name"`
	Icon         string     `json:"icon"`
	TrackingMode string     `json:"tracking_mode,omitempty"`
	StockUnit    string     `json:"stock_unit,omitempty"`
	TitleText    string     `json:"title_text,omitempty"`
	BadgeField   string     `json:"badge_field,omitempty"`
	Words        []string   `json:"words,omitempty"`
	SkipSources  []string   `json:"skip_sources,omitempty"`
	WhenTaken    string     `json:"when_taken,omitempty"`
	Fields       []Link     `json:"fields,omitempty"`
	Children     []Category `json:"children,omitempty"`
}

// Link is a field a category uses and how it uses it there.
type Link struct {
	Field          string            `json:"field"`
	Level          string            `json:"level"`
	Role           string            `json:"role"`
	Filterable     bool              `json:"filterable"`
	DefinesVariant bool              `json:"defines_variant,omitempty"`
	Label          string            `json:"label,omitempty"`
	Default        string            `json:"default,omitempty"`
	DefaultRule    string            `json:"default_rule,omitempty"`
	DefaultWhen    map[string]string `json:"default_when,omitempty"`
	Values         []string          `json:"values,omitempty"`
}

// Field is a global field definition, the key sources fill; its label is unique and categories
// show their own. Unit is the base unit of a number's measure and DefaultUnit the unit people
// write it in; Template joins the fields of a composed field, as "{cells}S". A choice field's
// values are its own, or those of the list it names.
type Field struct {
	Key           string     `json:"key"`
	Label         string     `json:"label"`
	Type          FieldType  `json:"type"`
	List          string     `json:"list,omitempty"`
	Unit          value.Unit `json:"unit,omitempty"`
	DefaultUnit   string     `json:"default_unit,omitempty"`
	EntryExponent *int       `json:"entry_exponent,omitempty"`
	Symmetric     bool       `json:"symmetric,omitempty"`
	Sort          string     `json:"sort,omitempty"`
	Range         bool       `json:"range,omitempty"`
	Template      string     `json:"template,omitempty"`
	Values        []Value    `json:"values,omitempty"`
}

// Value is one value of a choice field.
type Value struct {
	Key              string   `json:"key"`
	Label            string   `json:"label"`
	FullName         string   `json:"full_name,omitempty"`
	Abbreviation     string   `json:"abbreviation,omitempty"`
	BadgeColor       string   `json:"badge_color,omitempty"`
	NormallyUncoated bool     `json:"normally_uncoated,omitempty"`
	Security         bool     `json:"security,omitempty"`
	UnderMore        bool     `json:"under_more,omitempty"`
	Aliases          []string `json:"aliases,omitempty"`
}

type fieldsFile struct {
	Version int     `json:"version"`
	Fields  []Field `json:"fields"`
}

type listsFile struct {
	Version int    `json:"version"`
	Lists   []List `json:"lists"`
}

// Load reads the embedded categories and fields and checks them; the error lists every problem.
func Load() (*Set, error) { return LoadFS(taxonomy.Data, "data") }

// LoadFS reads dir/fields.json, dir/lists.json when there is one and dir/categories/*.json from
// fsys and checks them.
func LoadFS(fsys fs.FS, dir string) (*Set, error) {
	var ff fieldsFile
	if err := readJSON(fsys, path.Join(dir, "fields.json"), &ff); err != nil {
		return nil, err
	}
	var lf listsFile
	if err := readJSON(fsys, path.Join(dir, "lists.json"), &lf); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	names, err := fs.Glob(fsys, path.Join(dir, "categories", "*.json"))
	if err != nil {
		return nil, fmt.Errorf("category: list files: %w", err)
	}
	s := &Set{FieldsVersion: ff.Version, Fields: ff.Fields, ListsVersion: lf.Version, Lists: lf.Lists}
	for _, name := range names {
		var t Top
		if err := readJSON(fsys, name, &t); err != nil {
			return nil, err
		}
		s.Tops = append(s.Tops, t)
	}
	slices.SortStableFunc(s.Tops, func(a, b Top) int { return a.Position - b.Position })
	s.fillFromLists()
	if err := s.Validate(); err != nil {
		return s, err
	}
	return s, nil
}

func readJSON(fsys fs.FS, name string, v any) error {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return fmt.Errorf("category: read %s: %w", name, err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("category: read %s: %w", name, err)
	}
	return nil
}

// fillFromLists gives each field that names a list the list's entries as its values.
func (s *Set) fillFromLists() {
	byKey := map[string][]Value{}
	for _, l := range s.Lists {
		byKey[l.Key] = l.Entries
	}
	for i := range s.Fields {
		if f := &s.Fields[i]; f.List != "" && len(f.Values) == 0 {
			f.Values = slices.Clone(byKey[f.List])
		}
	}
}

// Walk calls fn for every category in the set, parents before children, with its depth (1 for a
// top-level category) and its parent, nil for a top-level one.
func (s *Set) Walk(fn func(c *Category, depth int, parent *Category)) {
	for i := range s.Tops {
		walk(&s.Tops[i].Category, 1, nil, fn)
	}
}

func walk(c *Category, depth int, parent *Category, fn func(*Category, int, *Category)) {
	fn(c, depth, parent)
	for i := range c.Children {
		walk(&c.Children[i], depth+1, c, fn)
	}
}

var templateField = regexp.MustCompile(`\{([^{}]+)\}`)

// Validate returns every problem in the set, joined; nil when there is none.
func (s *Set) Validate() error {
	v := validator{fields: map[string]Field{}, lists: map[string]List{}}
	v.checkLists(s.Lists)
	v.checkFields(s.Fields)
	v.checkCategories(s)
	return errors.Join(v.problems...)
}

type validator struct {
	fields   map[string]Field
	lists    map[string]List
	problems []error
}

func (v *validator) add(format string, args ...any) {
	v.problems = append(v.problems, fmt.Errorf(format, args...))
}

func (v *validator) checkLists(lists []List) {
	names := map[string]string{}
	for _, l := range lists {
		if _, dup := v.lists[l.Key]; dup {
			v.add("list %q is defined twice", l.Key)
		}
		v.lists[l.Key] = l
		if other, dup := names[strings.ToLower(l.Name)]; dup && other != l.Key {
			v.add("lists %q and %q are both named %q", other, l.Key, l.Name)
		}
		names[strings.ToLower(l.Name)] = l.Key
		seen := map[string]bool{}
		for _, e := range l.Entries {
			if seen[e.Key] {
				v.add("list %q has entry %q twice", l.Key, e.Key)
			}
			seen[e.Key] = true
		}
	}
}

func (v *validator) checkFields(fields []Field) {
	labels := map[string]string{}
	for _, f := range fields {
		if _, dup := v.fields[f.Key]; dup {
			v.add("field %q is defined twice", f.Key)
		}
		v.fields[f.Key] = f
		if other, dup := labels[strings.ToLower(f.Label)]; dup && other != f.Key {
			v.add("fields %q and %q are both labeled %q", other, f.Key, f.Label)
		}
		labels[strings.ToLower(f.Label)] = f.Key
		v.checkList(f)
		seen := map[string]bool{}
		for _, val := range f.Values {
			if seen[val.Key] {
				v.add("field %q has value %q twice", f.Key, val.Key)
			}
			seen[val.Key] = true
		}
		if f.Type == Number {
			v.checkUnit(f)
		}
	}
}

func (v *validator) checkList(f Field) {
	if f.List == "" {
		return
	}
	l, ok := v.lists[f.List]
	switch {
	case f.Type != Choice:
		v.add("field %q names list %q but is not a choice field", f.Key, f.List)
	case !ok:
		v.add("field %q names unknown list %q", f.Key, f.List)
	case !slices.EqualFunc(f.Values, l.Entries, func(a, b Value) bool { return a.Key == b.Key }):
		v.add("field %q names list %q and has values of its own", f.Key, f.List)
	}
}

func (v *validator) checkUnit(f Field) {
	if f.Unit != value.Plain {
		if _, ok := value.MeasureOf(f.Unit); !ok {
			v.add("field %q: unit %q is not the base of a measure", f.Key, f.Unit)
			return
		}
	}
	if f.DefaultUnit == "" {
		return
	}
	m, ok := value.MeasureOf(f.Unit)
	if !ok || !slices.ContainsFunc(m.Units, func(u value.UnitInfo) bool { return u.Key == f.DefaultUnit }) {
		v.add("field %q: default unit %q is not a unit of %q", f.Key, f.DefaultUnit, f.Unit)
	}
}

func (v *validator) checkCategories(s *Set) {
	keys := map[string]bool{}
	s.Walk(func(c *Category, depth int, _ *Category) {
		if keys[c.Key] {
			v.add("category %q is defined twice", c.Key)
		}
		keys[c.Key] = true
		if depth > MaxDepth {
			v.add("category %q is at depth %d, deeper than %d", c.Key, depth, MaxDepth)
		}
	})
	for _, t := range s.Tops {
		v.checkLinks(&t.Category, map[string]bool{}, map[string]string{})
		for _, old := range slices.Sorted(maps.Keys(t.Renamed)) {
			if target := t.Renamed[old]; !keys[target] {
				v.add("category %q renames %q to %q, which is no category", t.Category.Key, old, target)
			}
		}
	}
}

// checkLinks checks the links of c and the categories below it; linked are the fields the
// categories above link and labels what each of them is called there.
func (v *validator) checkLinks(c *Category, linked map[string]bool, labels map[string]string) {
	linked, labels = maps.Clone(linked), maps.Clone(labels)
	for _, l := range c.Fields {
		f, ok := v.fields[l.Field]
		if !ok {
			v.add("category %q links unknown field %q", c.Key, l.Field)
			continue
		}
		linked[l.Field] = true
		labels[l.Field] = cmp.Or(l.Label, f.Label)
		for _, val := range l.Values {
			if !slices.ContainsFunc(f.Values, func(x Value) bool { return x.Key == val }) {
				v.add("category %q narrows field %q to %q, which it does not have", c.Key, l.Field, val)
			}
		}
	}
	for _, l := range c.Fields {
		f, ok := v.fields[l.Field]
		if !ok || f.Type != Composed {
			continue
		}
		for _, m := range templateField.FindAllStringSubmatch(f.Template, -1) {
			if !linked[m[1]] {
				v.add("category %q: composed field %q uses %q, which the category does not link or inherit", c.Key, f.Key, m[1])
			}
		}
	}
	byLabel := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(labels)) {
		label := strings.ToLower(labels[key])
		if other, dup := byLabel[label]; dup {
			v.add("category %q shows fields %q and %q both as %q", c.Key, other, key, labels[key])
		}
		byLabel[label] = key
	}
	for i := range c.Children {
		v.checkLinks(&c.Children[i], linked, labels)
	}
}
