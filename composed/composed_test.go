package composed_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/rplanier/anypart-taxonomy/composed"
)

func TestRenderJoinsThePiecesThatAreThere(t *testing.T) {
	tests := []struct {
		name, template string
		values         map[string]string
		want           string
	}{
		{"every piece", "{thread-size}×{length}", map[string]string{"thread-size": "M3", "length": "12"}, "M3×12"},
		{"a missing last piece drops its separator", "{thread-size}×{length}", map[string]string{"thread-size": "M3"}, "M3"},
		{"a missing first piece drops its separator", "{thread-size}×{length}", map[string]string{"length": "12"}, "12"},
		{"a missing middle piece joins its neighbours", "{a}×{b}×{c}", map[string]string{"a": "1", "c": "3"}, "1×3"},
		{"text after the last piece", "{cells}S", map[string]string{"cells": "3"}, "3S"},
		{"text after a missing last piece", "{cells}S", nil, ""},
		{"text before the first piece", "({a}-{b})", map[string]string{"a": "1", "b": "2"}, "(1-2)"},
		{"text before a missing first piece", "({a}-{b})", map[string]string{"b": "2"}, "2)"},
		{"words between pieces", "{connector-family} to {second-end}", map[string]string{"connector-family": "USB-A", "second-end": "USB-C"}, "USB-A to USB-C"},
		{"pieces as written", "{width}×{height}", map[string]string{"width": `3/4″`, "height": "20 mm"}, `3/4″×20 mm`},
		{"nothing at all", "{a}×{b}", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tpl, err := composed.Parse(tt.template)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.template, err)
			}
			if got := tpl.Render(func(k string) string { return tt.values[k] }); got != tt.want {
				t.Errorf("Render = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseRefusesTemplatesThatNameNothingOrBreak(t *testing.T) {
	for _, text := range []string{"", "plain text", "{open", "{}", "{a{b}}"} {
		if _, err := composed.Parse(text); err == nil {
			t.Errorf("Parse(%q) succeeded, want an error", text)
		}
	}
}

func TestKeysListsEachFieldOnceInOrder(t *testing.T) {
	tpl, err := composed.Parse("{b}×{a}×{b}")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{"b", "a"}, tpl.Keys()); diff != "" {
		t.Errorf("Keys (-want +got):\n%s", diff)
	}
}
