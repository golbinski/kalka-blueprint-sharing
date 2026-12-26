---
kalka_parent: 09372c02-7e40-4ee1-bf21-e3f062af904f
repo: golbinski/kalka
base_sha: 8aa89f216e7315b05292204b8bc7f9c9d6429af2
---

# Open project folder… in the app

## Scope

The switcher's project rows, the daemon serving the projects opened from them, and the way back to the teams. The page itself is `kalka-view.md`.

## Goals

```goals
goal AC1: Open project folder… in the switcher opens the folder's page on a port of its own
  realizes parent#G2

goal AC2: The switcher lists the last ten project folders opened, latest first,
    marks one that is gone, and forgets one on request
  realizes parent#G2

goal AC3: The project page links back to the teams
  realizes parent#G2
```

## Trace

```trace
lane business

step B1: A person picks a folder under Open project folder…
  realizes AC1
  next B2
step B2: Its page opens, and the folder moves to the top of the list
  realizes AC2
  next B3
step B3: The kalka logo on the page goes back to the teams
  realizes AC3

lane code

step C1: List, open and forget project folders over the local API
  realizes B1
  ref gh:internal/daemon/project.go#L200-L228
  next C2
step C2: Serve each folder once, on a loopback port with the daemon's token
  realizes B2
  ref gh:internal/daemon/project.go#L135-L171
  guards parent#own-cookie
  next C3
step C3: Name the token cookie after the port
  realizes B2
  ref gh:internal/daemon/api.go#L29-L32
  guards parent#own-cookie
  next C4
step C4: Show the project bar with the way back, and the rows in the switcher
  realizes B3
  ref gh:web/src/Projects.tsx#L9-L103
```

## Not checked

The desktop app follows the page to another loopback port; that was tried in a browser only.
