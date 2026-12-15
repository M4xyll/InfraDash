// Package realtime pushes bus events to browsers over WebSocket
// (docs/architecture.md §7).
//
// Flow: an authenticated client POSTs /api/v1/realtime/ticket and receives a
// single-use ticket valid 30 s, then opens GET /api/v1/realtime/ws?ticket=…
// (browsers cannot set headers on WebSocket handshakes, hence tickets instead
// of cookies + CSRF). The ticket carries a snapshot of the caller's principal;
// every event is only delivered to clients subscribed to its topic AND holding
// one of events.TopicPermissions[topic].
//
// Protocol (JSON text frames):
//
//	client → server  {"type":"subscribe","topics":["status","metrics"]}
//	                 {"type":"unsubscribe","topics":["metrics"]}
//	                 {"type":"ping"}
//	server → client  {"type":"event","topic":"status","event":"asset.status_changed","data":{…},"at":"…"}
//	                 {"type":"pong"}
//
// Unknown or malformed client messages are ignored. Slow clients never block
// publishers: each client has a bounded queue and is disconnected with 1008
// (policy violation) when it overflows. Connections are closed with 1001
// (going away) on shutdown and after a maximum lifetime (~1 h) so that
// permission changes and revocations eventually apply; clients must reconnect
// with a fresh ticket.
package realtime
