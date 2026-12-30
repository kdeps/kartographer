package codegraph

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMergeVariantsJoinsCallsAndKeepsADirectCallDirect(t *testing.T) {
	callees, inferred := mergeVariants([]map[string]bool{
		{"p.a": true, "p.b": false},
		{"p.b": true, "p.c": false},
	})
	assert.Equal(t, []string{"p.a", "p.b", "p.c"}, callees)
	assert.Equal(t, map[string]bool{"p.c": true}, inferred)
}

// A package with tests is built two times, so a function that takes a
// function value has two variants: only the one built with the tests calls
// the closure of the test. The index must have that edge on each build.
func TestBuildGivesTheSameEdgesOnEachRun(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/var\n\ngo 1.21\n",
		"p/p.go": "package p\n\nfunc Apply(f func() int) int { return f() }\n\n" +
			"func Plain() int { return Apply(one) }\n\nfunc one() int { return 1 }\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\n" +
			"func TestApply(t *testing.T) {\n\tif Apply(func() int { return 2 }) != 2 {\n\t\tt.Fail()\n\t}\n}\n",
	}
	for name, text := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
	}
	var first [][2]string
	for run := range 8 {
		ix, err := Build(dir)
		require.NoError(t, err)
		edges := ix.Edges()
		assert.Contains(t, edges, [2]string{"example.com/var/p.Apply", "example.com/var/p.TestApply$1"})
		assert.Contains(t, edges, [2]string{"example.com/var/p.Apply", "example.com/var/p.one"})
		if run == 0 {
			first = edges
			continue
		}
		assert.Equal(t, first, edges)
	}
}
