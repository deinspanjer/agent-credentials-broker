package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Error is fixed text that the interface may show. A handler returns one to
// tell the user what failed. Any other error reaches the interface as
// errFailed, so no provider or library text can.
type Error string

func (e Error) Error() string { return string(e) }

const (
	errBadMessage    Error = "The app sent a message that it cannot read."
	errUnknownAction Error = "The app asked for an action that it does not have."
	errFailed        Error = "The action failed."
)

// Handler answers one action. body is the message's body, or nil when the
// message has none. The result is encoded as JSON.
type Handler func(body json.RawMessage) (any, error)

// Router passes each message from the interface to the handler of its
// action and encodes the handler's reply.
//
// A message is {"action": NAME, "body": VALUE}. A reply is
// {"result": VALUE} or {"error": TEXT}.
type Router struct {
	handlers map[string]Handler
}

// NewRouter returns a router for the given actions. The map must not change
// afterwards.
func NewRouter(handlers map[string]Handler) *Router {
	return &Router{handlers: handlers}
}

type message struct {
	Action string          `json:"action"`
	Body   json.RawMessage `json:"body"`
}

// Handle answers one message. The web view layer calls it from a new
// goroutine for each message.
func (r *Router) Handle(raw []byte) []byte {
	var msg message
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&msg) != nil || decoder.Decode(&struct{}{}) != io.EOF || msg.Action == "" {
		return replyError(errBadMessage)
	}
	handler, ok := r.handlers[msg.Action]
	if !ok {
		return replyError(errUnknownAction)
	}
	if bytes.Equal(msg.Body, []byte("null")) {
		msg.Body = nil
	}
	result, err := handler(msg.Body)
	if err != nil {
		var fixed Error
		if errors.As(err, &fixed) {
			return replyError(fixed)
		}
		return replyError(errFailed)
	}
	encoded, err := json.Marshal(struct {
		Result any `json:"result"`
	}{result})
	if err != nil {
		return replyError(errFailed)
	}
	return encoded
}

func replyError(text Error) []byte {
	encoded, _ := json.Marshal(struct {
		Error string `json:"error"`
	}{string(text)})
	return encoded
}
