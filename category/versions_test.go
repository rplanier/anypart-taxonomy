package category_test

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	taxonomy "github.com/rplanier/anypart-taxonomy"
)

var update = flag.Bool("update", false, "rewrite testdata/versions.golden")

const versionsFile = "testdata/versions.golden"

var versionLine = regexp.MustCompile(`(?m)^\s*"version": (\d+),\n`)

// An install takes a starter file only when its version goes up, so every change to a file's
// content needs a new version. The golden file holds each file's version and a hash of the rest.
func TestEveryChangedStarterFileHasANewVersion(t *testing.T) {
	paths := []string{"data/fields.json", "data/lists.json"}
	cats, err := fs.Glob(taxonomy.Data, "data/categories/*.json")
	if err != nil {
		t.Fatal(err)
	}
	paths = append(paths, cats...)
	slices.Sort(paths)
	var lines []string
	now := map[string][2]string{}
	for _, p := range paths {
		b, err := fs.ReadFile(taxonomy.Data, p)
		if err != nil {
			t.Fatal(err)
		}
		m := versionLine.FindSubmatch(b)
		if m == nil {
			t.Fatalf("%s has no version", p)
		}
		sum := sha256.Sum256(versionLine.ReplaceAll(b, nil))
		hash := hex.EncodeToString(sum[:8])
		now[p] = [2]string{string(m[1]), hash}
		lines = append(lines, fmt.Sprintf("%s %s %s", p, m[1], hash))
	}
	got := strings.Join(lines, "\n") + "\n"
	if *update {
		if err := os.WriteFile(versionsFile, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(versionsFile)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			continue
		}
		have, ok := now[f[0]]
		if ok && have[1] != f[2] && have[0] == f[1] {
			t.Errorf("%s changed but is still version %s: raise its version so installs take the change", f[0], f[1])
		}
	}
	if diff := cmp.Diff(string(b), got); diff != "" {
		t.Errorf("%s is out of date; after raising the versions run go test ./category -update (-want +got):\n%s", versionsFile, diff)
	}
}
