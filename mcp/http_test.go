package mcp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandlerAnswersAPostedRequest(t *testing.T) {
	srv := &Server{Name: "kartographer", Version: "test", Tools: []Tool{{
		Name: "echo", Description: "echo", InputSchema: map[string]any{"type": "object"},
		Handle: func(json.RawMessage) (string, error) { return "hi", nil },
	}}}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"name":"echo"`)
}

func TestHandlerAcceptsANotificationWithoutABody(t *testing.T) {
	srv := &Server{Name: "kartographer", Version: "test"}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Post(ts.URL, "application/json", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusAccepted, resp.StatusCode)
}

func TestHandlerRefusesOtherMethods(t *testing.T) {
	srv := &Server{Name: "kartographer", Version: "test"}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
	assert.Equal(t, http.MethodPost, resp.Header.Get("Allow"))
}

func TestHandlerChecksTheOriginOfWebPages(t *testing.T) {
	srv := &Server{Name: "kartographer", Version: "test", AllowedOrigins: []string{"https://app.example.com"}}
	for origin, want := range map[string]int{
		"":                          http.StatusOK,
		"http://localhost:3000":     http.StatusOK,
		"http://127.0.0.1:8080":     http.StatusOK,
		"http://[::1]:8080":         http.StatusOK,
		"https://app.example.com":   http.StatusOK,
		"https://evil.example":      http.StatusForbidden,
		"http://localhost.evil.com": http.StatusForbidden,
		"null":                      http.StatusForbidden,
		"http://%zz":                http.StatusForbidden,
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		assert.Equal(t, want, rec.Code, "origin %q", origin)
	}
}

func TestAPanicInAToolIsAnErrorOfThatCall(t *testing.T) {
	srv := &Server{Tools: []Tool{{Name: "bad", Handle: func(json.RawMessage) (string, error) { panic("boom") }}}}
	var out strings.Builder
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"bad"}}` + "\n"
	require.NoError(t, srv.Serve(strings.NewReader(call+`{"jsonrpc":"2.0","id":2,"method":"ping"}`+"\n"), &out))
	assert.Contains(t, out.String(), "bad failed: boom")
	assert.Contains(t, out.String(), `"isError":true`)
	assert.Contains(t, out.String(), `"id":2`, "the server answers the next request")
}
