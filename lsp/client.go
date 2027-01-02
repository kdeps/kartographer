// Package lsp is a minimal Language Server Protocol client over stdio. It
// covers the requests a code graph needs: initialize, document symbols and
// call hierarchy.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Client is one running language server.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.Closer
	r      *bufio.Reader
	nextID int
	// timeout is how long one request may take.
	timeout time.Duration
	// failed is the error that broke the connection. No request works after it.
	failed error
}

const (
	// requestTimeout is long, since a server may load the project first.
	requestTimeout = 2 * time.Minute
	// closeTimeout is how long a server may take to exit.
	closeTimeout = 5 * time.Second
	// maxMessageBytes caps one message from a server.
	maxMessageBytes = 256 << 20
)

// ErrTimeout is returned when a server does not answer a request in time.
var ErrTimeout = errors.New("the language server did not answer in time")

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Start runs the server command and returns a client connected to it.
func Start(bin string, args ...string) (*Client, error) {
	cmd := exec.CommandContext(context.Background(), bin, args...) //nolint:gosec // the command comes from the registry
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Client{cmd: cmd, stdin: stdin, stdout: stdout, r: bufio.NewReader(stdout), timeout: requestTimeout}, nil
}

// Call sends a request and decodes its result into result. When the server does
// not answer in time it is stopped, and this and every later call fails.
func (c *Client) Call(method string, params, result any) error {
	if c.failed != nil {
		return c.failed
	}
	var late atomic.Bool
	timer := time.AfterFunc(c.timeout, func() {
		late.Store(true)
		c.kill()
	})
	defer timer.Stop()
	msg, err := c.roundTrip(method, params)
	if err != nil {
		if late.Load() {
			err = ErrTimeout
		}
		c.failed = fmt.Errorf("lsp %s: %w", method, err)
		return c.failed
	}
	if msg.Error != nil {
		return fmt.Errorf("lsp %s: %s", method, msg.Error.Message)
	}
	if result == nil || len(msg.Result) == 0 {
		return nil
	}
	return json.Unmarshal(msg.Result, result)
}

// roundTrip sends a request and returns the answer to it. Its error means that
// the connection is broken, not that the server refused the request.
func (c *Client) roundTrip(method string, params any) (message, error) {
	c.nextID++
	id := json.RawMessage(strconv.Itoa(c.nextID))
	if err := c.write(message{JSONRPC: "2.0", ID: id, Method: method, Params: marshal(params)}); err != nil {
		return message{}, err
	}
	for {
		msg, err := c.read()
		if err != nil {
			return message{}, err
		}
		if msg.Method != "" {
			// A server request or notification. Requests get a null reply so
			// the server does not wait on us.
			if len(msg.ID) > 0 {
				if err := c.write(message{JSONRPC: "2.0", ID: msg.ID, Result: json.RawMessage("null")}); err != nil {
					return message{}, err
				}
			}
			continue
		}
		if string(msg.ID) == string(id) {
			return msg, nil
		}
	}
}

// Notify sends a notification, which gets no reply.
func (c *Client) Notify(method string, params any) error {
	return c.write(message{JSONRPC: "2.0", Method: method, Params: marshal(params)})
}

// kill stops the server. It closes the pipes too, since a child process of the
// server can hold them open.
func (c *Client) kill() {
	_ = c.cmd.Process.Kill()
	_ = c.stdin.Close()
	_ = c.stdout.Close()
}

// Close shuts the server down, and stops it when it does not exit by itself.
func (c *Client) Close() {
	_ = c.stdin.Close()
	timer := time.AfterFunc(closeTimeout, c.kill)
	defer timer.Stop()
	_ = c.cmd.Wait()
}

func marshal(v any) json.RawMessage {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}

func (c *Client) write(m message) error {
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.stdin, "Content-Length: %d\r\n\r\n%s", len(body), body)
	return err
}

func (c *Client) read() (message, error) {
	length := -1
	for {
		line, err := c.r.ReadString('\n')
		if err != nil {
			return message{}, err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			break
		}
		if v, ok := strings.CutPrefix(line, "Content-Length:"); ok {
			length, err = strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return message{}, err
			}
		}
	}
	if length < 0 {
		return message{}, errors.New("missing Content-Length header")
	}
	if length > maxMessageBytes {
		return message{}, fmt.Errorf("a message of %d bytes is too large", length)
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(c.r, body); err != nil {
		return message{}, err
	}
	var m message
	return m, json.Unmarshal(body, &m)
}
