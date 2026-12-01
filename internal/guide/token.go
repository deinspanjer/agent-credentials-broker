package guide

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// Token is a token read from the provider's page. It cannot be printed or
// serialized: every format verb prints a fixed text, and every encoder
// fails. Only Use passes its value on, to the store's save.
type Token struct {
	value []byte
}

const tokenText = "[token]"

var errToken = errors.New("a token cannot be serialized")

// Hold returns a held token when value has the form: the prefix, then
// letters, digits, and underscores, 20 to 255 characters in all.
func Hold(value, form string) (*Token, bool) {
	if form == "" || !strings.HasPrefix(value, form) || len(value) < len(form)+20 || len(value) > 255 ||
		!tokenPattern.MatchString(value) {
		return nil, false
	}
	return &Token{value: []byte(value)}, true
}

// Use passes the value to save, which must not keep the slice.
func (t *Token) Use(save func(value []byte) error) error {
	if t == nil || t.value == nil {
		return errors.New("no token is held")
	}
	return save(t.value)
}

// Clear overwrites the value. A cleared token holds nothing.
func (t *Token) Clear() {
	if t == nil {
		return
	}
	clear(t.value)
	t.value = nil
}

// Format prints a fixed text for every verb.
func (Token) Format(f fmt.State, _ rune) { io.WriteString(f, tokenText) }

func (Token) String() string { return tokenText }

func (Token) GoString() string { return tokenText }

func (Token) LogValue() slog.Value { return slog.StringValue(tokenText) }

func (Token) MarshalJSON() ([]byte, error) { return nil, errToken }

func (Token) MarshalText() ([]byte, error) { return nil, errToken }

func (Token) MarshalBinary() ([]byte, error) { return nil, errToken }

func (Token) GobEncode() ([]byte, error) { return nil, errToken }
