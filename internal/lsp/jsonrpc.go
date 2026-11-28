// Package lsp is a small Language Server Protocol client for gopls.
//
// It deliberately implements only what Go's needs: JSON-RPC 2.0 framing
// over stdio, a single open document, and pass-through of the language
// feature requests the editor uses. Results stay as raw JSON: the frontend
// translates LSP types into Monaco types, so this package does not have to
// model the entire protocol.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// ErrClosed is returned for calls on a closed connection.
var ErrClosed = errors.New("lsp connection closed")

// RPCError is an error response from the server.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("lsp error %d: %s", e.Code, e.Message) }

type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *RPCError        `json:"error,omitempty"`
}

type response struct {
	result json.RawMessage
	err    error
}

// Handler serves messages initiated by the server. For requests, the
// returned value is sent back as the result.
type Handler interface {
	Notify(method string, params json.RawMessage)
	Request(method string, params json.RawMessage) (any, *RPCError)
}

// Conn is a JSON-RPC 2.0 connection with LSP base-protocol framing.
//
// One goroutine (readLoop) owns the reader. Callers block on a per-call
// channel that the reader fills, so many requests can be in flight at once.
type Conn struct {
	w       io.Writer
	wmu     sync.Mutex // serialises frames on the writer
	handler Handler

	nextID  atomic.Int64
	mu      sync.Mutex
	pending map[int64]chan response
	closed  bool
	done    chan struct{}
	err     error
}

// NewConn starts reading from r. Call Done to learn when the peer is gone.
func NewConn(r io.Reader, w io.Writer, h Handler) *Conn {
	c := &Conn{w: w, handler: h, pending: map[int64]chan response{}, done: make(chan struct{})}
	go c.readLoop(bufio.NewReaderSize(r, 64<<10))
	return c
}

// Done is closed when the connection ends.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Err returns why the connection ended.
func (c *Conn) Err() error {
	<-c.done
	return c.err
}

func (c *Conn) write(m message) error {
	m.JSONRPC = "2.0"
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := fmt.Fprintf(c.w, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err = c.w.Write(body)
	return err
}

// Notify sends a notification.
func (c *Conn) Notify(method string, params any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}
	return c.write(message{Method: method, Params: raw})
}

// Call sends a request and waits for its response. If ctx ends first the
// server is told with $/cancelRequest.
func (c *Conn) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	id := c.nextID.Add(1)
	idRaw := json.RawMessage(strconv.FormatInt(id, 10))
	ch := make(chan response, 1)

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, ErrClosed
	}
	c.pending[id] = ch
	c.mu.Unlock()

	if err := c.write(message{ID: &idRaw, Method: method, Params: raw}); err != nil {
		c.forget(id)
		return nil, err
	}
	select {
	case r := <-ch:
		return r.result, r.err
	case <-ctx.Done():
		c.forget(id)
		_ = c.Notify("$/cancelRequest", map[string]int64{"id": id})
		return nil, ctx.Err()
	}
}

func (c *Conn) forget(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *Conn) readLoop(r *bufio.Reader) {
	err := c.readMessages(r)
	c.mu.Lock()
	c.closed = true
	c.err = err
	for id, ch := range c.pending {
		ch <- response{err: ErrClosed}
		delete(c.pending, id)
	}
	c.mu.Unlock()
	close(c.done)
}

func (c *Conn) readMessages(r *bufio.Reader) error {
	tp := textproto.NewReader(r)
	for {
		hdr, err := tp.ReadMIMEHeader()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.EOF
			}
			return fmt.Errorf("read header: %w", err)
		}
		n, err := strconv.Atoi(strings.TrimSpace(hdr.Get("Content-Length")))
		if err != nil || n < 0 || n > 64<<20 {
			return fmt.Errorf("bad Content-Length %q", hdr.Get("Content-Length"))
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			return fmt.Errorf("read body: %w", err)
		}
		var m message
		if err := json.Unmarshal(body, &m); err != nil {
			continue // skip malformed frames rather than killing the session
		}
		c.dispatch(m)
	}
}

func (c *Conn) dispatch(m message) {
	switch {
	case m.ID != nil && m.Method == "": // response
		id, err := strconv.ParseInt(string(*m.ID), 10, 64)
		if err != nil {
			return
		}
		c.mu.Lock()
		ch, ok := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if !ok {
			return // cancelled or unknown
		}
		if m.Error != nil {
			ch <- response{err: m.Error}
		} else {
			ch <- response{result: m.Result}
		}
	case m.ID != nil: // request from server
		// Answer in a goroutine so a slow handler never stalls the reader.
		go func() {
			res, rerr := c.handler.Request(m.Method, m.Params)
			reply := message{ID: m.ID}
			if rerr != nil {
				reply.Error = rerr
			} else {
				raw, _ := json.Marshal(res)
				reply.Result = raw
			}
			_ = c.write(reply)
		}()
	default: // notification
		c.handler.Notify(m.Method, m.Params)
	}
}
