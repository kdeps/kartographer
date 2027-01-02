package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const modeEnv = "KARTOGRAPHER_FAKE_LSP"

// TestMain lets the test binary act as a language server, so that the client is
// tested against a real process.
func TestMain(m *testing.M) {
	if mode := os.Getenv(modeEnv); mode != "" {
		fakeServer(mode)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeServer reports two functions in each file, where caller calls leaf and
// also uses it as a value.
func fakeServer(mode string) {
	conn := &Client{stdin: os.Stdout, r: bufio.NewReader(os.Stdin)}
	for {
		msg, err := conn.read()
		if err != nil {
			if mode == "stays" {
				time.Sleep(time.Minute)
			}
			return
		}
		if len(msg.ID) == 0 || msg.Method == "" {
			continue
		}
		switch {
		case mode == "silent":
			time.Sleep(time.Minute)
		case mode == "huge":
			fmt.Printf("Content-Length: %d\r\n\r\n", maxMessageBytes+1)
			continue
		case mode == "dies" && msg.Method == "textDocument/prepareCallHierarchy":
			return
		}
		var p struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Position position `json:"position"`
		}
		_ = json.Unmarshal(msg.Params, &p)
		uri := p.TextDocument.URI
		name := func(line int) span { return span{position{line, 4}, position{line, 8}} }
		var result any
		switch msg.Method {
		case "initialize":
			// A request of the server itself, which needs an answer.
			_ = conn.write(message{JSONRPC: "2.0", ID: json.RawMessage(`"s1"`), Method: "workspace/configuration"})
			result = map[string]any{}
		case "textDocument/documentSymbol":
			result = []docSymbol{
				{Name: "leaf", Kind: kindFunction, Range: span{position{0, 0}, position{1, 8}}, SelectionRange: name(0)},
				{Name: "caller", Kind: kindFunction, Range: span{position{2, 0}, position{4, 8}}, SelectionRange: name(2)},
				{Name: "other", Kind: kindFunction, Range: span{position{5, 0}, position{6, 8}}, SelectionRange: name(5)},
			}
		case "textDocument/prepareCallHierarchy":
			if mode == "nocalls" {
				_ = conn.write(message{JSONRPC: "2.0", ID: msg.ID, Error: &struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				}{-32601, "method not found"}})
				continue
			}
			result = []callItem{{Name: "f", URI: uri, SelectionRange: name(p.Position.Line)}}
		case "callHierarchy/incomingCalls":
			var in struct {
				Item callItem `json:"item"`
			}
			_ = json.Unmarshal(msg.Params, &in)
			result = []any{}
			if in.Item.SelectionRange.Start.Line == 0 {
				result = []map[string]any{{"from": callItem{Name: "caller", URI: in.Item.URI, SelectionRange: name(2)}}}
			}
		case "textDocument/references":
			result = []location{}
			if p.Position.Line == 0 {
				result = []location{{URI: uri, Range: name(3)}, {URI: uri, Range: name(6)}}
			}
		}
		_ = conn.write(message{JSONRPC: "2.0", ID: msg.ID, Result: marshal(result)})
	}
}

func analyzeWith(t *testing.T, mode string) (Result, error) {
	t.Helper()
	t.Setenv(modeEnv, mode)
	root := t.TempDir()
	src := strings.Repeat("line of code\n", 7)
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.x"), []byte(src), 0o600))
	return Analyze(root, "x", []string{os.Args[0]}, []string{"a.x"})
}

func TestAnalyzeReadsFunctionsCallsAndUses(t *testing.T) {
	res, err := analyzeWith(t, "good")
	require.NoError(t, err)
	require.Len(t, res.Funcs, 3)
	assert.Equal(t, Func{Key: "a.x::leaf", File: "a.x", Name: "leaf", Line: 1, End: 2, Col: 4}, res.Funcs[0])
	assert.Equal(t, map[string][]string{"a.x::caller": {"a.x::leaf"}}, res.Calls)
	assert.Equal(t, []Ref{{Target: "a.x::leaf", From: "a.x::other", File: "a.x", Line: 7}}, res.Refs,
		"the use inside caller is the call edge, so only the other one is a reference")
	assert.False(t, res.NoCallHierarchy)
}

func TestAnalyzeKeepsFunctionsWithoutCallHierarchy(t *testing.T) {
	res, err := analyzeWith(t, "nocalls")
	require.NoError(t, err)
	assert.Len(t, res.Funcs, 3)
	assert.Empty(t, res.Calls)
	assert.True(t, res.NoCallHierarchy)
}

func TestAnalyzeFailsWhenTheServerDiesHalfway(t *testing.T) {
	_, err := analyzeWith(t, "dies")
	assert.Error(t, err, "a result with holes must not look complete")
}

func TestAnalyzeFailsOnATooLargeMessage(t *testing.T) {
	_, err := analyzeWith(t, "huge")
	assert.ErrorContains(t, err, "too large")
}

func TestCallStopsAServerThatDoesNotAnswer(t *testing.T) {
	t.Setenv(modeEnv, "silent")
	c, err := Start(os.Args[0])
	require.NoError(t, err)
	c.timeout = 100 * time.Millisecond
	start := time.Now()
	require.ErrorIs(t, c.Call("initialize", nil, nil), ErrTimeout)
	require.ErrorIs(t, c.Call("initialize", nil, nil), ErrTimeout, "a broken connection stays broken")
	c.Close()
	assert.Less(t, time.Since(start), 10*time.Second)
}

func TestCloseStopsAServerThatStays(t *testing.T) {
	t.Setenv(modeEnv, "stays")
	c, err := Start(os.Args[0])
	require.NoError(t, err)
	start := time.Now()
	c.Close()
	assert.Less(t, time.Since(start), closeTimeout+10*time.Second)
}

func TestStartFailsOnAMissingCommand(t *testing.T) {
	_, err := Start(filepath.Join(t.TempDir(), "absent"))
	assert.Error(t, err)
}
