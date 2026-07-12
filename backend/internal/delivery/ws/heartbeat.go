package ws

import "time"

// Standard gorilla-websocket ping/pong deadlines: the server pings well
// before pongWait expires, so a client that never responds gets its
// connection closed instead of leaking forever.
const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
)
