// Package lxwire defines the one-action line-delimited JSON protocol.
// The worker sends zero or more requests, then exactly one result or error.
package lxwire

import "encoding/json"

const (
	MaxScript   = 256 << 10
	MaxRequests = 8
	MaxResponse = 1 << 20
	MaxResult   = 1 << 20
	MaxURL      = 4096
)

type Job struct {
	Script, Origin, Action, Source, Keyword, ID, Quality, Env string
}

// Kind is "request" (URL), "result" (Data), or "error" (no detail).
// Search Data is a JSON array of tracks. Other actions return the native LX
// JSON values. init returns the sources dictionary, not the outer envelope.
type Message struct {
	Kind, URL string
	Data      json.RawMessage
}

// Each GET request receives one Reply. Body is plain text, optionally JSON.
type Reply struct {
	Status int
	Body   string
	Failed bool
}
