# The rendezvous protocol

How two kalka installations find each other. This is the first of four
layers: once a data channel is open and both sides have proven their keys,
the [peer-to-peer protocol](peer-protocol.md) takes over. Hosting the server
is a separate guide, [rendezvous.md](rendezvous.md); how the PeerJS servers
behave in detail is in [peerjs.md](peerjs.md).

## 1. What the rendezvous is for

The rendezvous introduces peers and, when a direct connection fails, relays
their encrypted traffic. It is never trusted: peer identity is checked end to
end, against the keys the team logs bind. A malicious or compromised server
can keep members apart; it cannot read a document or pose as a member.

kalka speaks the PeerJS server WebSocket protocol (`OPEN`, `OFFER`, `ANSWER`,
`CANDIDATE`, `HEARTBEAT`, `LEAVE`, `EXPIRE`, `ERROR`, `ID-TAKEN`), so one
client works against three servers:

| Server | Key-ID proof | ICE with TURN | For |
|---|---|---|---|
| `kalka-rendezvous` | checked | `/kalka/ice` | teams; the recommended setup |
| stock `peerjs-server` | ignored | no (STUN default) | trying it out on a LAN |
| the public PeerJS cloud (`peerjs-cloud`) | ignored | the library's defaults | demos only; the app shows a permanent notice |

Only signaling is PeerJS. What flows on the data channel is kalka's own
protocol; browser PeerJS clients cannot take part.

## 2. Peer IDs

Each installation generates an ed25519 key on first run and registers one ID,
derived from its public key:

```
key_id = "kalka-k" + hex(SHA-256("kalka-key-v1|" + pubkey))[0:32]
```

There is no directory. To reach a member, kalka derives the ID of the key the
team log binds to them and dials it; a joiner dials the inviter's key from the
invite token. A second registration of a taken ID gets `ID-TAKEN`, shown as
"this identity is already online on another machine".

**Key-ID proof.** On `kalka-rendezvous` an ID cannot be registered without the
key. The client adds a query parameter

```
kproof = base64url(pubkey) "." unix-seconds "." base64url(sig)
sig    = ed25519 over "kalka-keyid-v1\n" + id + "\n" + unix-seconds
```

and the server refuses the registration unless the ID matches the key, the
signature verifies and the time is within five minutes. Other servers ignore
the parameter, so there anyone holding a public key (every teammate does) can
occupy the ID and keep its owner offline; they still fail the handshake.

## 3. ICE

In order of precedence: `ice_servers` from the configuration; `GET
<rendezvous-origin>/kalka/ice`, which `kalka-rendezvous` answers with STUN and
TURN servers and credentials that expire (12 hours by default; a 404 from
other servers is normal); a public STUN server. TURN over TCP and TLS on 443
must work, since many managed networks block UDP.

## 4. The handshake

Once the data channel (`kalka/1`) is open and before anything else flows:

1. Each side sends `hello {proto, proto_min, features, email, pubkey, nonce}`.
2. Each side checks that the ID it dialed, or was dialed from, is the key ID
   of the presented key. A squatter fails here.
3. Each side sends `auth {sig}`, signing `"kalka-auth-v1" ‖ own DTLS
   fingerprint ‖ peer DTLS fingerprint ‖ peer nonce`, and verifies the peer's
   against the presented key, with fingerprints read from the DTLS transport
   itself, never from the SDP the server relayed. This binds the key to this
   very channel, so a server in the middle is detected.
4. The responder checks the key against its team logs: the first message
   must be a `team_sync` for a team in which both are members once the log
   operations it brings are merged, or the `hello` must carry an invite proof.
   Anything else ends with `bye` `not-member`, and nothing is recorded about
   the caller.

The session then runs at the lower of the two `proto` versions; if that is
below either side's `proto_min`, it ends with `bye` `proto`.

## 5. Invite tokens: the first contact

Before a joiner is in any team log, trust rests on the invite token alone.
The token (one line of base32, or a `kalka://join/<token>` link) holds the
team's name and hash, the inviting owner's public key and email, the invited
email, a 32-byte one-time secret, an expiry (72 hours by default) and the
rendezvous address. kalka never sends it: the owner passes it on. The joiner dials the inviter's key ID and
sends a `hello` carrying `invite {id, team, proof}`, an HMAC under the secret
over both public keys and the team. The owner's installation admits them and
appends `add-member` to the team log. Whoever passes the token on is trusted
with it; it is single use and expires. The full flow is in the specification,
19.7.

## 6. The trust boundary

| The rendezvous learns | It never learns |
|---|---|
| Each installation's key ID, IP address and when it is online | Emails, team names, rosters |
| Who connects to whom, when, and how much they send | Any document, entry or log operation (DTLS end to end) |
| With TURN, the encrypted bytes it relays | The keys' private halves |

What protects the exchange is the team log, not the server: every peer is a
pair of email and key a log binds, every message after the handshake is on a
channel bound to that key, and everything written is checked against the
team's keys before it is applied.
