package secret

import (
	"fmt"
	"log/slog"
)

// redacted is what every way of printing a Value shows.
const redacted = "[redacted]"

// Value holds a resolved secret. Every formatting path prints "[redacted]": fmt verbs
// (%v, %+v, %#v, %s, %q, %x...), JSON, text marshaling and slog. The bytes are reachable
// only through a closure: when reflection prints a struct that holds a Value in an
// unexported field, fmt cannot call its methods, and a func is the one kind it prints as an
// address at every depth and for every verb. A pointer is not enough: a wrong verb sends it
// to fmt's badVerb, which follows it. Copies share the bytes, so Wipe on one clears them all.
type Value struct{ bytes func() *[]byte }

func newValue(b []byte) Value { return Value{bytes: func() *[]byte { return &b }} }

// Reveal returns the secret bytes, or nil for the zero Value. Use it only to write the value
// into a child process's stdin or environment, or to the pipe of secret-resolve.
func (v Value) Reveal() []byte {
	if v.bytes == nil {
		return nil
	}
	return *v.bytes()
}

// Wipe overwrites the bytes with zeros and empties every copy of v, so the secret does not
// linger in memory longer than it is needed.
func (v Value) Wipe() {
	if v.bytes == nil {
		return
	}
	b := v.bytes()
	clear(*b)
	*b = nil
}

// String returns "[redacted]".
func (Value) String() string { return redacted }

// GoString returns "[redacted]", for %#v.
func (Value) GoString() string { return redacted }

// Format prints "[redacted]" for every verb and flag.
func (Value) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// MarshalText returns "[redacted]"; JSON and other text encoders use it.
func (Value) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue returns "[redacted]" for slog.
func (Value) LogValue() slog.Value { return slog.StringValue(redacted) }
