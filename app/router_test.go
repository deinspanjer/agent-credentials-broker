package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

type stubCall struct {
	body json.RawMessage
}

func stubRouter(t *testing.T) (*Router, *[]stubCall) {
	t.Helper()
	var calls []stubCall
	record := func(body json.RawMessage) { calls = append(calls, stubCall{body: body}) }
	return NewRouter(map[string]Handler{
		"echo": func(body json.RawMessage) (any, error) {
			record(body)
			var value any
			if body != nil {
				if err := json.Unmarshal(body, &value); err != nil {
					return nil, err
				}
			}
			return map[string]any{"echo": value}, nil
		},
		"fixed": func(body json.RawMessage) (any, error) {
			record(body)
			return nil, fmt.Errorf("wrapped: %w", Error("The store is locked."))
		},
		"provider": func(body json.RawMessage) (any, error) {
			record(body)
			return nil, errors.New("provider said: token ghp_EXAMPLE is invalid")
		},
		"unencodable": func(body json.RawMessage) (any, error) {
			record(body)
			return func() {}, nil
		},
	}), &calls
}

func TestRouterPassesTheBodyAndReturnsTheResult(t *testing.T) {
	router, calls := stubRouter(t)
	got := string(router.Handle([]byte(`{"action":"echo","body":{"login":"octo-dev"}}`)))
	if want := `{"result":{"echo":{"login":"octo-dev"}}}`; got != want {
		t.Fatalf("reply = %s, want %s", got, want)
	}
	if len(*calls) != 1 || string((*calls)[0].body) != `{"login":"octo-dev"}` {
		t.Fatalf("calls = %v", *calls)
	}
}

func TestRouterPassesNoBodyAsNil(t *testing.T) {
	router, calls := stubRouter(t)
	for _, raw := range []string{`{"action":"echo"}`, `{"action":"echo","body":null}`} {
		if got, want := string(router.Handle([]byte(raw))), `{"result":{"echo":null}}`; got != want {
			t.Fatalf("%s: reply = %s, want %s", raw, got, want)
		}
	}
	for _, call := range *calls {
		if call.body != nil {
			t.Fatalf("body = %q, want nil", call.body)
		}
	}
}

func TestRouterRefusesUnreadableMessagesWithoutCallingAHandler(t *testing.T) {
	for _, raw := range []string{
		``,
		`not json`,
		`"echo"`,
		`{"body":{}}`,
		`{"action":""}`,
		`{"action":"echo","extra":1}`,
		`{"action":"echo"} {"action":"echo"}`,
		`{"action":7}`,
	} {
		router, calls := stubRouter(t)
		if got, want := string(router.Handle([]byte(raw))), `{"error":"The app sent a message that it cannot read."}`; got != want {
			t.Errorf("%q: reply = %s, want %s", raw, got, want)
		}
		if len(*calls) != 0 {
			t.Errorf("%q: a handler ran", raw)
		}
	}
}

func TestRouterRefusesAnUnknownAction(t *testing.T) {
	router, calls := stubRouter(t)
	got := string(router.Handle([]byte(`{"action":"unlock"}`)))
	if want := `{"error":"The app asked for an action that it does not have."}`; got != want {
		t.Fatalf("reply = %s, want %s", got, want)
	}
	if len(*calls) != 0 {
		t.Fatal("a handler ran")
	}
}

func TestRouterReturnsOnlyFixedErrorText(t *testing.T) {
	router, _ := stubRouter(t)
	for action, want := range map[string]string{
		"fixed":       `{"error":"The store is locked."}`,
		"provider":    `{"error":"The action failed."}`,
		"unencodable": `{"error":"The action failed."}`,
	} {
		if got := string(router.Handle([]byte(`{"action":"` + action + `"}`))); got != want {
			t.Errorf("%s: reply = %s, want %s", action, got, want)
		}
	}
}
