package category_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/rplanier/anypart-taxonomy/category"
)

func problems(err error) []string {
	var multi interface{ Unwrap() []error }
	if !errors.As(err, &multi) {
		return nil
	}
	var out []string
	for _, e := range multi.Unwrap() {
		out = append(out, e.Error())
	}
	return out
}

func TestLoadValidatesTheRealData(t *testing.T) {
	s, err := category.Load()
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}
	tops, categories := len(s.Tops), 0
	s.Walk(func(*category.Category, int, *category.Category) { categories++ })
	if tops != 13 || categories < 400 || len(s.Fields) < 900 {
		t.Errorf("Load() read %d top-level files, %d categories and %d fields; the data is larger", tops, categories, len(s.Fields))
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	tests := []struct {
		name string
		dir  string
		want []string
	}{
		{"valid", "valid", nil},
		{"unknown field", "unknown-field", []string{
			`category "thing" links unknown field "ghost"`,
		}},
		{"narrowing to a value the field lacks", "bad-narrowing", []string{
			`category "thing" narrows field "color" to "green", which it does not have`,
		}},
		{"composed field naming a field not linked", "composed-missing", []string{
			`category "thing": composed field "pack" uses "cells", which the category does not link or inherit`,
		}},
		{"units", "bad-unit", []string{
			`field "size": unit "furlong" is not the base of a measure`,
			`field "length": default unit "ohm" is not a unit of "metre"`,
			`field "plain": default unit "metre" is not a unit of ""`,
		}},
		{"duplicate keys", "duplicates", []string{
			`field "resistance" is defined twice`,
			`field "color" has value "red" twice`,
			`category "thing" is defined twice`,
		}},
		{"depth over four", "too-deep", []string{
			`category "e" is at depth 5, deeper than 4`,
		}},
		{"renamed target missing", "renamed-missing", []string{
			`category "a" renames "old" to "gone", which is no category`,
		}},
		{"lists", "bad-lists", []string{
			`list "material" has entry "brass" twice`,
			`list "material" is defined twice`,
			`lists "material" and "metal" are both named "MATERIAL"`,
			`field "material" names list "material" and has values of its own`,
			`field "finish" names unknown list "ghost"`,
			`field "length" names list "material" but is not a choice field`,
			`fields "size" and "bearing-size" are both labeled "size"`,
			`category "screws" shows fields "size" and "thread" both as "Size"`,
		}},
		{"several at once", "everything", []string{
			`field "resistance" is defined twice`,
			`category "a" links unknown field "ghost"`,
			`category "a" narrows field "color" to "green", which it does not have`,
			`category "thing": composed field "pack" uses "cells", which the category does not link or inherit`,
			`category "a" renames "x" to "nowhere", which is no category`,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := category.LoadFS(os.DirFS("testdata/"+tt.dir), ".")
			if diff := cmp.Diff(tt.want, problems(err)); diff != "" {
				t.Errorf("LoadFS(%s) problems mismatch (-want +got):\n%s", tt.dir, diff)
			}
		})
	}
}

func TestAFieldNamingAListTakesItsEntries(t *testing.T) {
	s, err := category.LoadFS(os.DirFS("testdata/lists"), ".")
	if err != nil {
		t.Fatalf("LoadFS() = %v", err)
	}
	want := []category.Value{{Key: "brass", Label: "Brass"}, {Key: "steel", Label: "Steel", Aliases: []string{"carbon steel"}}}
	for _, f := range s.Fields {
		if diff := cmp.Diff(want, f.Values); diff != "" {
			t.Errorf("field %q values mismatch (-want +got):\n%s", f.Key, diff)
		}
	}
}

func TestLoadRejectsAKeyTheFormatDoesNotHave(t *testing.T) {
	_, err := category.LoadFS(os.DirFS("testdata/unknown-key"), ".")
	if err == nil || !strings.Contains(err.Error(), `unknown field "colour"`) {
		t.Fatalf("LoadFS() = %v, want an error naming the unknown key", err)
	}
}

func TestLoadFSReportsMissingFiles(t *testing.T) {
	_, err := category.LoadFS(os.DirFS("testdata/none"), ".")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadFS() = %v, want a missing file", err)
	}
}

func TestWalkVisitsParentsBeforeChildren(t *testing.T) {
	s, err := category.LoadFS(os.DirFS("testdata/valid"), ".")
	if err != nil {
		t.Fatal(err)
	}
	type visit struct {
		Key, Parent string
		Depth       int
	}
	var got []visit
	s.Walk(func(c *category.Category, depth int, parent *category.Category) {
		v := visit{Key: c.Key, Depth: depth}
		if parent != nil {
			v.Parent = parent.Key
		}
		got = append(got, v)
	})
	want := []visit{{"parts", "", 1}, {"group", "parts", 2}, {"thing", "group", 3}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Walk visits mismatch (-want +got):\n%s", diff)
	}
}
