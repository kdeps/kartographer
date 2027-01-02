package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kdeps/kartographer/codegraph"
	"github.com/kdeps/kartographer/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// configure gives the command the rules it needs; the tests use no real policy.
func configure(t *testing.T) {
	t.Helper()
	require.NoError(t, codegraph.Configure([]byte("ranking:\n  name_weight: 3\n  path_weight: 1\n  degree_weight: 0.1\n  body_lines: 30\n")))
}

func TestLoadBuildsFreshWithNoCache(t *testing.T) {
	configure(t)
	ix, err := load("../../codegraph/testdata/fixture", true)
	require.NoError(t, err)
	assert.Equal(t, "example.com/fx", ix.Module)
	assert.NotEmpty(t, ix.Symbols)
}

func TestLoadUsesSavedIndex(t *testing.T) {
	configure(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	first, err := load("../../codegraph/testdata/fixture", false)
	require.NoError(t, err)
	second, err := load("../../codegraph/testdata/fixture", false)
	require.NoError(t, err)
	assert.Equal(t, len(first.Symbols), len(second.Symbols))
}

func TestLoadFailsOnMissingDirectory(t *testing.T) {
	configure(t)
	_, err := load("../../codegraph/testdata/nope", true)
	assert.Error(t, err)
}

func TestListenWithoutAHostIsThisComputerOnly(t *testing.T) {
	assert.Equal(t, "127.0.0.1:8080", httpServer(":8080", nil).Addr)
	assert.Equal(t, "0.0.0.0:8080", httpServer("0.0.0.0:8080", nil).Addr)
	assert.NotZero(t, httpServer(":8080", nil).ReadTimeout)
}

// findSymbol asks srv for a symbol, as a client does.
func findSymbol(t *testing.T, srv *mcp.Server, term string) string {
	t.Helper()
	params, err := json.Marshal(map[string]any{"name": "find_symbol", "arguments": map[string]any{"term": term}})
	require.NoError(t, err)
	var out strings.Builder
	require.NoError(t, srv.Serve(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+string(params)+"}\n"), &out))
	return out.String()
}

func TestKeepFreshIndexesChangedFiles(t *testing.T) {
	configure(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("PATH", "") // tree-sitter, so that each build is fast
	dir := t.TempDir()
	file := filepath.Join(dir, "a.py")
	require.NoError(t, os.WriteFile(file, []byte("def before(): pass\n"), 0o600))
	seen, err := codegraph.Fingerprint(dir)
	require.NoError(t, err)
	ix, err := load(dir, true)
	require.NoError(t, err)
	srv := &mcp.Server{Tools: codegraph.Tools(ix)}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		keepFresh(ctx, srv, dir, seen, 10*time.Millisecond, io.Discard)
	}()
	defer func() { cancel(); <-done }()

	assert.Contains(t, findSymbol(t, srv, "before"), "a.py::before")
	require.NoError(t, os.WriteFile(file, []byte("def before(): pass\n\ndef after_edit(): pass\n"), 0o600))
	assert.Eventually(t, func() bool {
		return strings.Contains(findSymbol(t, srv, "after_edit"), "a.py::after_edit")
	}, 10*time.Second, 20*time.Millisecond)
}
