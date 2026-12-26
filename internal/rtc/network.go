// Package rtc connects a node to its peers over WebRTC (spec 9.4): it
// registers with a PeerJS server for signaling, and opens the data channels
// that package transport speaks its protocol on. It is what the daemon
// gives a node as its transport.Network.
package rtc

import (
	"context"
	"net/url"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/golbinski/kalka/internal/peerid"
	"github.com/golbinski/kalka/internal/peerjs"
	"github.com/golbinski/kalka/internal/transport"
)

// ICERefresh is how often ICE servers (and TURN credentials) are fetched.
var ICERefresh = 10 * time.Minute

// Network is the WebRTC network. Its zero value is ready to use.
type Network struct {
	mu  sync.Mutex
	ice []webrtc.ICEServer
	at  time.Time
	of  peerjs.Server // whose servers ice are
}

// registered is an endpoint with the signaling connection it runs on.
type registered struct {
	*Endpoint
	sig *Client
}

func (r registered) Close() {
	r.Endpoint.Close()
	_ = r.sig.Close()
}

func (r registered) Err() error { return r.sig.Err() }

// Register connects to the rendezvous server under r.ID.
func (n *Network) Register(ctx context.Context, r transport.Registration) (transport.Endpoint, error) {
	sig, err := DialQuery(ctx, r.Server, r.ID, url.Values{peerid.ProofParam: {r.Proof}})
	if err != nil {
		return nil, err
	}
	ice := func() []webrtc.ICEServer { return n.servers(r) }
	ice() // before the first connection needs them
	return registered{NewEndpoint(sig, Options{ICE: ice, Loopback: r.Loopback, RelayOnly: r.RelayOnly}), sig}, nil
}

// servers are the ICE servers of a registration, kept for ICERefresh.
func (n *Network) servers(r transport.Registration) []webrtc.ICEServer {
	if r.Loopback {
		return nil
	}
	n.mu.Lock()
	ice := n.ice
	fresh := ice != nil && n.of == r.Server && time.Since(n.at) < ICERefresh
	n.mu.Unlock()
	if fresh {
		return ice
	}
	var configured []webrtc.ICEServer
	for _, s := range r.ICEServers {
		configured = append(configured, webrtc.ICEServer{URLs: s.URLs, Username: s.Username, Credential: s.Credential})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ice, _, _ = ResolveICE(ctx, configured, r.Server, r.Cloud)
	n.mu.Lock()
	n.ice, n.at, n.of = ice, time.Now(), r.Server
	n.mu.Unlock()
	return ice
}
