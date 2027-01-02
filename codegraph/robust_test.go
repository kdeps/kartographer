package codegraph

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pythonModule is a module of one Python file, whose language server is the
// given shell script.
func pythonModule(t *testing.T, server string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake language server is a shell script")
	}
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "pyright-langserver"), []byte(server), 0o700)) //nolint:gosec // must run
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.py"), []byte("def leaf():\n    pass\n\ndef top():\n    leaf()\n"), 0o600))
	return dir
}

func TestAFailedLanguageServerDoesNotStopTheIndex(t *testing.T) {
	dir, cache := pythonModule(t, "#!/bin/sh\nexit 1\n"), t.TempDir()
	ix, err := BuildCached(dir, cache)
	require.NoError(t, err)
	assert.Contains(t, ix.Symbols, "a.py::leaf", "tree-sitter takes over")
	require.Len(t, ix.Missing, 1)
	assert.Contains(t, ix.Missing[0], "python: pyright-langserver failed")
	entries, err := os.ReadDir(cache)
	require.NoError(t, err)
	assert.Empty(t, entries, "an index with less in it is not saved")
}

func TestBuildCachedGivesTheIndexWhenItCannotSave(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notADir, nil, 0o600))
	ix, err := BuildCached("testdata/fixture", filepath.Join(notADir, "cache"))
	require.NoError(t, err)
	assert.NotEmpty(t, ix.Symbols)
}

func TestFingerprintSkipsAnUnreadableFolder(t *testing.T) {
	dir := t.TempDir()
	closed := filepath.Join(dir, "closed")
	require.NoError(t, os.Mkdir(closed, 0o000))
	_, err := Fingerprint(dir)
	require.NoError(t, err)
	_, err = Fingerprint(filepath.Join(dir, "absent"))
	assert.Error(t, err)
}

func TestConfigureRefusesNegativeNumbers(t *testing.T) {
	before := rules
	assert.EqualError(t, Configure([]byte("ranking:\n  body_lines: -1\n")), "ranking.body_lines must not be negative")
	assert.EqualError(t, Configure([]byte("limits:\n  fetch_bytes: -1\n")), "limits.fetch_bytes must not be negative")
	assert.Equal(t, before, rules, "refused rules change nothing")
}

func TestImportsExportsStaysInsideTheModule(t *testing.T) {
	ix := &Index{Root: t.TempDir()}
	for _, file := range []string{"../x.go", "/etc/x.go", "a/../../x.go"} {
		_, _, err := ix.ImportsExports(file)
		assert.ErrorIs(t, err, errOutside, file)
	}
}

func TestCutEndsAtAWholeCharacter(t *testing.T) {
	assert.Equal(t, "é", cut("éé", 3))
	assert.Equal(t, "éé", cut("éé", 4))
	assert.Empty(t, cut("éé", 1))
	assert.Empty(t, cut("éé", -1))
}

// withLimits sets limits for one test.
func withLimits(t *testing.T, set func()) {
	t.Helper()
	before := rules
	t.Cleanup(func() { rules = before })
	set()
}

// oneFunction is an index with the single function big, of n characters or more.
func oneFunction(t *testing.T, n int) *Index {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.py"), []byte("def big(): "+strings.Repeat("x", n)), 0o600))
	ix := &Index{Root: dir, Symbols: map[string]Symbol{"a.py::big": {Name: "a.py::big", File: "a.py", Line: 1}}}
	ix.setDeps(map[string][]string{})
	return ix
}

func callTool(t *testing.T, ix *Index, name string, args string) string {
	t.Helper()
	for _, tool := range Tools(ix) {
		if tool.Name == name {
			out, err := tool.Handle(json.RawMessage(args))
			require.NoError(t, err)
			return out
		}
	}
	t.Fatalf("no tool %s", name)
	return ""
}

func TestFetchWithoutALimitGivesTheWholeBody(t *testing.T) {
	withLimits(t, func() { rules.Limits.FetchBytes = 0 })
	assert.Contains(t, callTool(t, oneFunction(t, 10), "fetch", `{"id":"big"}`), "def big")
}

func TestQueryUsesTheConfiguredBudget(t *testing.T) {
	withLimits(t, func() { rules.Limits.QueryBudget = 3000 })
	out := callTool(t, oneFunction(t, 9000), "query", `{"question":"big"}`)
	assert.Greater(t, len(out), 2900)
	assert.Less(t, len(out), 3200)
}

func TestRenderSubgraphTakesTheLimitsOfItsSchema(t *testing.T) {
	assert.Equal(t, 1500, pickUpTo(1500, 300, maxRenderNodes))
	assert.Equal(t, 300, pickUpTo(maxRenderNodes+1, 300, maxRenderNodes))
}
