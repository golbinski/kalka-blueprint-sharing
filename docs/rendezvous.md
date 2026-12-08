# Hosting `kalka-rendezvous`

`kalka-rendezvous` is the rendezvous server a team runs on its own host (spec §9.6). This is the hosting guide; what the server does in the protocol, and what it can learn, is in [protocol-rendezvous.md](protocol-rendezvous.md). It introduces kalka installations to each other and, when direct connections fail, relays their traffic. Documents travel end to end encrypted between members, and each member checks the other's key against the team log, so the server never sees blueprint content and cannot impersonate anyone. It keeps no state on disk and has no user database, configuration directory or identity. Put SSO or network policy in front of it if you need access control.

It is a binary of its own, apart from the `kalka` client: download `kalka-rendezvous_<v>_<os>_<arch>.tar.gz` (`.zip` on Windows) from the release. The archive holds the one static binary and a README. `kalka-rendezvous version` prints its version; `-h` lists every flag.

## What it serves

| Where | What |
|---|---|
| `<path>peerjs` (WebSocket) | PeerJS-compatible signaling. |
| `/kalka/ice` | ICE servers with TURN credentials that expire (12 h by default). Always at the root of the origin (§9.4). |
| `/healthz` | `ok`, for load balancers. |
| `<path>` and `<path>peerjs/id` | PeerJS server info and a random id, as `peerjs-server` serves them. |
| TURN, UDP and TCP on `--turn-port` (3478) | The relay. Only on with `--turn-ip`. |
| TURN over TLS on `--turn-tls-port` (5349) | Only with `--tls-cert`. Use 443 on a separate IP where only HTTPS gets out. |

The server applies the same OFFER rules as the public PeerJS cloud: an OFFER needs `label`, `serialization` and parseable SDP. Otherwise the sender's socket is closed. It also limits clients (10 000) and messages queued for an offline peer (64 per peer).

Each kalka registers one id, derived from its public key (`kalka-k…`, §9.2). The server accepts it only with a fresh signature by that key (the `kproof` query parameter, §9.6), so nobody can occupy a teammate's id to keep them offline. The check keeps no state and needs no clock beyond a 5-minute window, so keep the host's clock in sync. On the public cloud or a plain `peerjs-server` the parameter is ignored and anyone holding a public key could take that id; a squatter is still caught in the handshake, since its key is not the one the team log binds.

## Smallest setup

On a host your team can reach:

```sh
export KALKA_TURN_SECRET=$(openssl rand -hex 32)   # keep it to survive restarts
./kalka-rendezvous --listen :9000 --turn-ip 203.0.113.10
```

Each user then sets `rendezvous: http://rdv.corp.example:9000`, in setup or in `config.yaml`. An invite carries the rendezvous, so a new member's setup form fills it in. The daemon fetches `/kalka/ice` on its own; nothing else needs configuring.

To keep it running, any supervisor will do. With systemd:

```ini
[Unit]
Description=kalka rendezvous
After=network-online.target

[Service]
ExecStart=/usr/local/bin/kalka-rendezvous --listen :9000 --turn-ip 203.0.113.10
EnvironmentFile=/etc/kalka-rendezvous.env
DynamicUser=yes
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

with `KALKA_TURN_SECRET=…` in `/etc/kalka-rendezvous.env` (mode 0600), or `--turn-secret-file`. Listening on a port below 1024 also needs `AmbientCapabilities=CAP_NET_BIND_SERVICE`.

## With TLS

Directly:

```sh
./kalka-rendezvous --listen :443 --tls-cert rdv.pem --tls-key rdv.key \
  --turn-ip 203.0.113.10 --turn-host rdv.corp.example --turn-tls-port 5349
```

Users set `rendezvous: https://rdv.corp.example`. `--turn-host` must be the name on the certificate: WebRTC clients verify the TURN server's certificate against the system roots.

Behind a reverse proxy that ends TLS, route `<path>peerjs` (with WebSocket upgrade) and `/kalka/ice` to the server. TURN cannot go through an HTTP proxy, so its ports must be reachable directly. For TURN over TLS, give the server the certificate and keep signaling on plain HTTP behind the proxy:

```sh
./kalka-rendezvous --listen 127.0.0.1:9000 --path /kalka-rdv/ --plain-http \
  --tls-cert rdv.pem --tls-key rdv.key --turn-ip 203.0.113.10 --turn-host rdv.corp.example
```

```nginx
location /kalka-rdv/ { proxy_pass http://127.0.0.1:9000; proxy_http_version 1.1;
                       proxy_set_header Upgrade $http_upgrade; proxy_set_header Connection upgrade;
                       proxy_read_timeout 120s; }
location = /kalka/ice { proxy_pass http://127.0.0.1:9000; }
```

Users set `rendezvous: https://corp.example/kalka-rdv/`. The proxy's read timeout must be longer than the 5 s client heartbeat; the server drops a client that has been silent for 90 s.

## Options

- `--key`: a PeerJS key other than `peerjs`. Clients add `?key=` to their rendezvous URL. It is not a secret: it only keeps unrelated PeerJS clients apart.
- `--allow-origin`: browsers from other sites are refused by default, and the kalka daemon sends no Origin. Add patterns only for your own browser tooling.
- `--relay-bind`: the address relay sockets are opened on. On a host with several addresses, set it to the address `--turn-ip` points to.
- `--json`: prints the URL and the TURN URLs at startup, for scripts.

## Firewall

| Port | Protocol | Purpose |
|---|---|---|
| `--listen` | TCP | Signaling and `/kalka/ice` |
| 3478 | UDP and TCP | TURN |
| 5349 (or 443) | TCP | TURN over TLS |
| 49152–65535 | UDP | Relayed traffic (`--relay-ports`) |
