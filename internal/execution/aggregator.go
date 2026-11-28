package execution

import (
	"bytes"
	"fmt"
	"time"
	"unicode/utf8"

	"gos/internal/domain"
)

// aggregator is the single consumer of output chunks. Batching protects the
// UI from thousands of tiny events per second; the byte budget protects
// memory. Because only this goroutine touches its fields while the loop
// runs, no locking is needed (ownership instead of sharing).
type aggregator struct {
	max      int64
	em       *emitter
	interval time.Duration
	onLimit  func()

	total     int64
	truncated bool
	stdout    bytes.Buffer // full (bounded) transcript for the Result
	stderr    bytes.Buffer

	pendStream domain.Stream
	pending    bytes.Buffer
	carry      map[domain.Stream][]byte // incomplete UTF-8 sequences
}

const maxPendingBytes = 64 << 10

func (a *aggregator) loop(chunks <-chan chunk, finish <-chan struct{}) {
	a.carry = make(map[domain.Stream][]byte, 2)
	ticker := time.NewTicker(a.interval)
	defer ticker.Stop()
	for {
		select {
		case c := <-chunks:
			a.add(c)
		case <-ticker.C:
			a.flush()
		case <-finish:
			// Drain what is already buffered, without blocking.
			for {
				select {
				case c := <-chunks:
					a.add(c)
				default:
					a.flushCarry()
					a.flush()
					return
				}
			}
		}
	}
}

func (a *aggregator) add(c chunk) {
	if a.truncated {
		return // limit hit: discard; the program is being killed
	}
	data := c.data
	if room := a.max - a.total; int64(len(data)) > room {
		data = data[:room]
		a.truncated = true
	}
	a.total += int64(len(data))
	if c.stream == domain.StreamStdout {
		a.stdout.Write(data)
	} else {
		a.stderr.Write(data)
	}

	// Never split a multi-byte UTF-8 character across two events: JSON would
	// turn each half into U+FFFD.
	data = append(a.carry[c.stream], data...)
	cut := completeUTF8Prefix(data)
	a.carry[c.stream] = append([]byte(nil), data[cut:]...)
	data = data[:cut]

	if a.pendStream != c.stream && a.pending.Len() > 0 {
		a.flush()
	}
	a.pendStream = c.stream
	a.pending.Write(data)
	if a.pending.Len() >= maxPendingBytes {
		a.flush()
	}
	if a.truncated {
		a.flushCarry()
		a.flush()
		a.em.emit(domain.ExecutionEvent{
			Type: domain.EventOutput, Stream: domain.StreamSystem,
			Data: fmt.Sprintf("\n… output truncated at %s\n", formatBytes(a.max)),
		})
		a.onLimit()
	}
}

func (a *aggregator) flushCarry() {
	for s, rest := range a.carry {
		if len(rest) == 0 {
			continue
		}
		if a.pendStream != s && a.pending.Len() > 0 {
			a.flush()
		}
		a.pendStream = s
		a.pending.Write(rest)
		a.carry[s] = nil
	}
}

func (a *aggregator) flush() {
	if a.pending.Len() == 0 {
		return
	}
	a.em.emit(domain.ExecutionEvent{Type: domain.EventOutput, Stream: a.pendStream, Data: a.pending.String()})
	a.pending.Reset()
}

// completeUTF8Prefix returns the length of the longest prefix of b that
// does not end in the middle of a UTF-8 sequence.
func completeUTF8Prefix(b []byte) int {
	n := len(b)
	// A UTF-8 sequence is at most 4 bytes; look back at most 3.
	for i := 1; i <= 3 && i <= n; i++ {
		c := b[n-i]
		if c < 0x80 { // ASCII: everything up to here is complete
			return n
		}
		if utf8.RuneStart(c) {
			if utf8.FullRune(b[n-i:]) {
				return n
			}
			return n - i
		}
	}
	return n
}
