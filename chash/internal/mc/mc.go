// Package mc is a minimal client for the memcached meta protocol (memcached
// >= 1.6), used by the proxy to talk to both real memcached and the
// throttled test cache server.
//
// Look-aside reads use vivify-on-miss as a lease: the first reader of a
// missing key gets the W ("won") flag and a CAS token for an empty
// placeholder; it reads the database and fills with a CAS-guarded set.
// Writers delete the key after updating the database, which removes the
// placeholder, so a fill that raced with a write fails instead of caching a
// stale value. Readers that see the Z flag (someone else holds the lease)
// read the database without filling.
package mc

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"chash/internal/proto"
)

// ErrBusy is returned when the server rejected the request because it is
// overloaded ("SERVER_ERROR busy"); the connection remains usable.
var ErrBusy = errors.New("server busy")

func busy(line string) bool { return strings.HasPrefix(line, "SERVER_ERROR busy") }

// GetResult describes a meta-get reply.
type GetResult struct {
	Hit   bool   // a real value was returned
	Win   bool   // this client holds the fill lease (W)
	Other bool   // another client holds the lease (Z) and no value exists yet
	CAS   uint64 // CAS token of the item (placeholder or value)
}

// Get sends "mg <key> v c [N<ttl>]" and reads the reply into dst.
func Get(c *proto.Conn, key string, leaseTTL int, dst []byte) ([]byte, GetResult, error) {
	var r GetResult
	c.W.WriteString("mg ")
	c.W.WriteString(key)
	if leaseTTL > 0 {
		c.W.WriteString(" v c N")
		c.W.WriteString(strconv.Itoa(leaseTTL))
	} else {
		c.W.WriteString(" v c")
	}
	c.W.WriteString("\r\n")
	if err := c.Flush(); err != nil {
		return dst, r, err
	}
	line, err := c.ReadLine()
	if err != nil {
		return dst, r, err
	}
	if line == "EN" {
		return dst[:0], r, nil
	}
	if busy(line) {
		return dst, r, ErrBusy
	}
	if !strings.HasPrefix(line, "VA ") {
		return dst, r, fmt.Errorf("mg: unexpected %q", line)
	}
	f := strings.Fields(line)
	n, err := strconv.Atoi(f[1])
	if err != nil {
		return dst, r, err
	}
	for _, fl := range f[2:] {
		switch fl[0] {
		case 'c':
			r.CAS, _ = strconv.ParseUint(fl[1:], 10, 64)
		case 'W':
			r.Win = true
		case 'Z':
			r.Other = true
		}
	}
	if dst, err = c.ReadPayload(n+2, dst); err != nil {
		return dst, r, err
	}
	dst = dst[:n]
	// A placeholder created by vivify is empty; real values never are.
	r.Hit = n > 0 && !r.Win
	if n > 0 {
		r.Other = false
	}
	return dst, r, nil
}

// Set stores val. cas > 0 makes it conditional on the item still having that
// CAS token (lease fill). ttl 0 never expires. It reports whether it stored.
func Set(c *proto.Conn, key string, val []byte, cas uint64, ttl int) (bool, error) {
	c.W.WriteString("ms ")
	c.W.WriteString(key)
	c.W.WriteByte(' ')
	c.W.WriteString(strconv.Itoa(len(val)))
	if cas > 0 {
		c.W.WriteString(" C")
		c.W.WriteString(strconv.FormatUint(cas, 10))
	}
	if ttl > 0 {
		c.W.WriteString(" T")
		c.W.WriteString(strconv.Itoa(ttl))
	}
	c.W.WriteString("\r\n")
	c.W.Write(val)
	c.W.WriteString("\r\n")
	if err := c.Flush(); err != nil {
		return false, err
	}
	line, err := c.ReadLine()
	if err != nil {
		return false, err
	}
	switch {
	case busy(line):
		return false, ErrBusy
	case strings.HasPrefix(line, "HD"):
		return true, nil
	case strings.HasPrefix(line, "NS"), strings.HasPrefix(line, "EX"), strings.HasPrefix(line, "NF"):
		return false, nil
	}
	return false, fmt.Errorf("ms: unexpected %q", line)
}

// Delete removes key (invalidation after a database write).
func Delete(c *proto.Conn, key string) error {
	c.W.WriteString("md ")
	c.W.WriteString(key)
	c.W.WriteString("\r\n")
	if err := c.Flush(); err != nil {
		return err
	}
	line, err := c.ReadLine()
	if err != nil {
		return err
	}
	if strings.HasPrefix(line, "HD") || strings.HasPrefix(line, "NF") {
		return nil
	}
	return fmt.Errorf("md: unexpected %q", line)
}
