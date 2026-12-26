package transport

import (
	"context"
	"errors"

	"github.com/golbinski/kalka/internal/config"
	"github.com/golbinski/kalka/internal/peerjs"
)

// ErrOffline means the rendezvous server reported the peer absent.
var ErrOffline = errors.New("peer is offline")

// Presence is what a probe learned about a peer (spec 9.3).
type Presence string

const (
	Online  Presence = "online"
	Offline Presence = "offline"
	// Unknown: the server neither reported the id absent nor did the peer
	// answer before the probe gave up.
	Unknown Presence = "unknown"
)

// Registration is how a node registers with its rendezvous server.
type Registration struct {
	Server peerjs.Server
	// Cloud: the server is the public PeerJS cloud.
	Cloud bool
	// ID is the peer id, Proof what shows that it is this node's (spec 9.6).
	ID, Proof string
	// ICEServers are the configured ones; without any, those of the server.
	ICEServers []config.ICEServer
	// RelayOnly forces TURN.
	RelayOnly bool
	// Loopback allows loopback candidates (tests on one machine).
	Loopback bool
}

// Network registers a node and gives it an endpoint; rtc.Network is the
// real one.
type Network interface {
	Register(ctx context.Context, r Registration) (Endpoint, error)
}

// Endpoint dials and accepts connections under one registration.
type Endpoint interface {
	// Accept returns the next incoming connection; it fails once the
	// registration is gone, and Err then says why.
	Accept(ctx context.Context) (*Conn, error)
	// Dial connects to the peer with id dst; it fails with ErrOffline when
	// the server reports dst absent.
	Dial(ctx context.Context, dst string) (*Conn, error)
	// Probe asks whether dst is connected to the rendezvous.
	Probe(ctx context.Context, dst string) Presence
	// Close ends the registration. Open connections stay.
	Close()
	// Err is what ended the registration, if anything did.
	Err() error
}
