// Package composed computes a composed field: a template naming other fields of the category with
// literal text between them, such as "{thread-size}×{length}". The result is never stored.
package composed

import (
	"fmt"
	"slices"
	"strings"
)

// Template is a parsed template: the field keys it names in order, the text before each, and the
// text after the last.
type Template struct {
	pieces []piece
	after  string
}

type piece struct {
	key string
	// before is the literal text between the previous piece and this one; for the first piece,
	// the text before it.
	before string
}

// Parse reads a template. A field key is written in braces, which do not nest.
func Parse(text string) (Template, error) {
	var t Template
	literal := ""
	for rest := text; rest != ""; {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			literal += rest
			break
		}
		literal += rest[:open]
		end := strings.IndexByte(rest[open:], '}')
		if end < 0 {
			return Template{}, fmt.Errorf("composed: template %q has an unclosed brace", text)
		}
		key := rest[open+1 : open+end]
		if key == "" || strings.Contains(key, "{") {
			return Template{}, fmt.Errorf("composed: template %q has a bad field key %q", text, key)
		}
		t.pieces = append(t.pieces, piece{key: key, before: literal})
		literal = ""
		rest = rest[open+end+1:]
	}
	if len(t.pieces) == 0 {
		return Template{}, fmt.Errorf("composed: template %q names no field", text)
	}
	t.after = literal
	return t, nil
}

// Keys lists the field keys the template names, once each, in order.
func (t Template) Keys() []string {
	var out []string
	for _, p := range t.pieces {
		if !slices.Contains(out, p.key) {
			out = append(out, p.key)
		}
	}
	return out
}

// Render fills the template; text gives the value of the field with a key as written, empty when
// the item has none. An empty piece drops the text that joins it to its neighbours: text between
// pieces shows only when a piece before it does, text before the first piece shows with that
// piece, text after the last shows with that piece, and nothing shows when every piece is empty.
func (t Template) Render(text func(key string) string) string {
	var b strings.Builder
	for i, p := range t.pieces {
		s := text(p.key)
		if s == "" {
			continue
		}
		if b.Len() > 0 || i == 0 {
			b.WriteString(p.before)
		}
		b.WriteString(s)
		if i == len(t.pieces)-1 {
			b.WriteString(t.after)
		}
	}
	return b.String()
}
