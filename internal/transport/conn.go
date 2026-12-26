// Package transport is kalka's protocol between two peers (spec 8.3, 9.5):
// framed JSON messages on one reliable ordered channel, and channel binding
// that ties the encrypted session to the peers' identity keys. What opens
// the channel is not here but in package rtc, behind Endpoint, so a kalka
// that only reads carries no WebRTC.
package transport

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// Label is the data channel label: "length-prefixed JSON that starts
// with hello". It stays the same for every protocol version; versions are
// negotiated in hello (spec 9.5).
const Label = "kalka/1"

// ChunkSize is the largest single data channel message kalka writes.
const ChunkSize = 16 << 10

// MaxFrame bounds one protocol message: a 2 MiB blueprint JSON-encoded,
// with room for escaping.
const MaxFrame = 16 << 20

// Channel is the reliable ordered channel a Conn runs on.
type Channel interface {
	io.ReadWriteCloser
	SetReadDeadline(t time.Time) error
}

// Conn is an open data channel to one peer.
type Conn struct {
	rw     Channel
	remote string // peer id

	localFP, remoteFP [sha256.Size]byte

	rmu  sync.Mutex
	rbuf []byte
	wmu  sync.Mutex

	closeOnce sync.Once
	onClose   func()
}

// NewConn is a connection over an open channel. local and remote are the
// SHA-256 fingerprints of the two sides' certificates; onClose, if set,
// runs once when the connection closes.
func NewConn(ch Channel, peer string, local, remote [sha256.Size]byte, onClose func()) *Conn {
	return &Conn{rw: ch, remote: peer, localFP: local, remoteFP: remote, onClose: onClose}
}

// RemoteID is the PeerJS id of the other side: the id dialed, or the src of
// the offer that opened this connection.
func (c *Conn) RemoteID() string { return c.remote }

// Fingerprints returns SHA-256 fingerprints of the local and remote DTLS
// certificates, read from the DTLS transport (not from the SDP).
func (c *Conn) Fingerprints() (local, remote [sha256.Size]byte) { return c.localFP, c.remoteFP }

// Send writes one message as a 4-byte big-endian length and its JSON, in
// chunks of at most ChunkSize bytes.
func (c *Conn) Send(v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(payload) > MaxFrame {
		return fmt.Errorf("message of %d bytes exceeds %d", len(payload), MaxFrame)
	}
	frame := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(frame, uint32(len(payload)))
	copy(frame[4:], payload)
	c.wmu.Lock()
	defer c.wmu.Unlock()
	for len(frame) > 0 {
		n := min(len(frame), ChunkSize)
		if _, err := c.rw.Write(frame[:n]); err != nil {
			return err
		}
		frame = frame[n:]
	}
	return nil
}

// Envelope is a received message: its type and raw JSON.
type Envelope struct {
	Type string
	Raw  json.RawMessage
}

// Decode unmarshals the message into v.
func (e Envelope) Decode(v any) error { return json.Unmarshal(e.Raw, v) }

// Receive reads the next message. timeout bounds silence, not the
// message: every read that brings bytes renews it, so a large message
// over a slow link arrives as long as it keeps moving. A zero timeout
// waits indefinitely.
func (c *Conn) Receive(timeout time.Duration) (Envelope, error) {
	c.rmu.Lock()
	defer c.rmu.Unlock()
	renew := func() {
		if timeout > 0 {
			_ = c.rw.SetReadDeadline(time.Now().Add(timeout))
		} else {
			_ = c.rw.SetReadDeadline(time.Time{})
		}
	}
	renew()
	buf := make([]byte, 64<<10)
	for {
		if len(c.rbuf) >= 4 {
			n := binary.BigEndian.Uint32(c.rbuf)
			if n > MaxFrame {
				return Envelope{}, fmt.Errorf("peer sent a %d-byte message, limit %d", n, MaxFrame)
			}
			if len(c.rbuf) >= 4+int(n) {
				raw := append(json.RawMessage(nil), c.rbuf[4:4+n]...)
				c.rbuf = c.rbuf[4+n:]
				var head struct {
					Type string `json:"type"`
				}
				if err := json.Unmarshal(raw, &head); err != nil {
					return Envelope{}, fmt.Errorf("peer sent invalid JSON: %w", err)
				}
				return Envelope{Type: head.Type, Raw: raw}, nil
			}
		}
		k, err := c.rw.Read(buf)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return Envelope{}, io.EOF
			}
			return Envelope{}, err
		}
		c.rbuf = append(c.rbuf, buf[:k]...)
		if k > 0 {
			renew()
		}
	}
}

// Close closes the channel and what carries it.
func (c *Conn) Close() error {
	c.closeOnce.Do(func() {
		_ = c.rw.Close()
		if c.onClose != nil {
			c.onClose()
		}
	})
	return nil
}
