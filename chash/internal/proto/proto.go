// Package proto holds the small line-based wire protocol shared by the cache
// servers, backing store, proxy and membership service.
//
// Requests are one text line, optionally followed by a binary payload:
//
//	G <key> <size>          get (size is the value size the store should return)
//	S <key> <len>\n<bytes>  set
//	<ADMIN WORDS...>        admin commands (STATS, FLUSH, CAP, CRASH, ...)
//
// Replies are one line, optionally followed by a payload:
//
//	V <len>\n<bytes>   value found (cache/backend)
//	N                  not found (cache)
//	H <len>\n<bytes>   proxy: cache hit
//	M <len>\n<bytes>   proxy: miss filled from the backing store
//	O [text]           ok
//	J <json>           stats
//	E <message>        error
package proto

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// Zero is a shared buffer used as synthetic value content.
var Zero = make([]byte, 1<<20)

// Conn wraps a TCP connection with buffered I/O.
type Conn struct {
	C net.Conn
	R *bufio.Reader
	W *bufio.Writer
}

func NewConn(c net.Conn) *Conn {
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	c = countingConn{c}
	return &Conn{C: c, R: bufio.NewReaderSize(c, 16<<10), W: bufio.NewWriterSize(c, 16<<10)}
}

func Dial(addr string, timeout time.Duration) (*Conn, error) {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	return NewConn(c), nil
}

func (c *Conn) Close() error { return c.C.Close() }

// ReadLine returns one line without the trailing newline.
func (c *Conn) ReadLine() (string, error) {
	s, err := c.R.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(s, "\r\n"), nil
}

// ReadPayload reads n bytes into buf (grown if needed) and returns it.
func (c *Conn) ReadPayload(n int, buf []byte) ([]byte, error) {
	if cap(buf) < n {
		buf = make([]byte, n)
	}
	buf = buf[:n]
	_, err := io.ReadFull(c.R, buf)
	return buf, err
}

// WriteValue writes "<tag> <len>\n<bytes>". A nil value writes len zero bytes.
func (c *Conn) WriteValue(tag byte, val []byte, n int) error {
	c.W.WriteByte(tag)
	c.W.WriteByte(' ')
	c.W.WriteString(strconv.Itoa(n))
	c.W.WriteByte('\n')
	for n > 0 {
		chunk := val
		if chunk == nil {
			chunk = Zero
		}
		if len(chunk) > n {
			chunk = chunk[:n]
		}
		if _, err := c.W.Write(chunk); err != nil {
			return err
		}
		n -= len(chunk)
		if val != nil {
			break
		}
	}
	return nil
}

func (c *Conn) WriteLine(s string) error {
	c.W.WriteString(s)
	return c.W.WriteByte('\n')
}

func (c *Conn) Flush() error { return c.W.Flush() }

// Call sends one admin line and returns the reply line.
func (c *Conn) Call(line string, timeout time.Duration) (string, error) {
	_ = c.C.SetDeadline(time.Now().Add(timeout))
	defer c.C.SetDeadline(time.Time{})
	if err := c.WriteLine(line); err != nil {
		return "", err
	}
	if err := c.Flush(); err != nil {
		return "", err
	}
	resp, err := c.ReadLine()
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(resp, "E ") {
		return resp, errors.New(resp[2:])
	}
	return resp, nil
}

// Admin dials addr, sends one admin line, and returns the reply.
func Admin(addr, line string, timeout time.Duration) (string, error) {
	c, err := Dial(addr, timeout)
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.Call(line, timeout)
}

// ParseLen parses the length field of "<tag> <len>".
func ParseLen(line string) (int, error) {
	if len(line) < 3 {
		return 0, fmt.Errorf("short reply %q", line)
	}
	return strconv.Atoi(line[2:])
}
