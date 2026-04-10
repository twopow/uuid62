// Package uuid62 provides a UUID type with base62 text encoding.
//
// UUID is a named type over github.com/google/uuid.UUID, so it has identical
// in-memory layout and can be cast to and from uuid.UUID for free. What
// differs is the text form: String() returns a 22-character base62 string
// instead of the canonical 36-character hyphenated hex. Base62 is roughly
// 40% shorter than hex, URL-safe, and unambiguous.
//
// The zero value is a valid UUID and encodes to 22 '0' characters.
package uuid62

import (
	"database/sql/driver"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// UUID is a 128-bit identifier with base62 text encoding. Its underlying
// type is google/uuid.UUID, so conversion in either direction is a free
// cast:
//
//	id := uuid62.UUID(uuid.New())
//	u  := uuid.UUID(id)
type UUID uuid.UUID

// Size is the length of a UUID in bytes.
const Size = 16

// EncodedLen is the length of the base62 text form of a UUID.
const EncodedLen = 22

// Nil is the zero UUID.
var Nil UUID

const base62Chars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

var base62Index [256]int8

func init() {
	for i := range base62Index {
		base62Index[i] = -1
	}
	for i := range len(base62Chars) {
		base62Index[base62Chars[i]] = int8(i)
	}
}

// ---------------------------------------------------------------------------
// Constructors
// ---------------------------------------------------------------------------

// New returns a random (version 4) UUID.
func New() UUID {
	return UUID(uuid.New())
}

// NewOrdered returns a time-ordered (version 7) UUID. Panics if the system
// random source is unavailable, matching the behavior of New.
func NewOrdered() UUID {
	return UUID(uuid.Must(uuid.NewV7()))
}

// FromUUID converts a google/uuid.UUID to a UUID.
func FromUUID(u uuid.UUID) UUID {
	return UUID(u)
}

// FromBytes constructs a UUID from a 16-byte slice.
func FromBytes(b []byte) (UUID, error) {
	u, err := uuid.FromBytes(b)
	if err != nil {
		return Nil, fmt.Errorf("uuid62: %w", err)
	}
	return UUID(u), nil
}

// Parse accepts the 22-character base62 form or any text form accepted by
// google/uuid.Parse (32-char hex, 36-char hyphenated hex, braced, urn:uuid:).
func Parse(s string) (UUID, error) {
	if len(s) == EncodedLen {
		return decodeBase62(s)
	}
	u, err := uuid.Parse(s)
	if err != nil {
		return Nil, fmt.Errorf("uuid62: %w", err)
	}
	return UUID(u), nil
}

// MustParse is like Parse but panics on error. Intended for compile-time
// constants and tests.
func MustParse(s string) UUID {
	id, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return id
}

// ---------------------------------------------------------------------------
// Methods
// ---------------------------------------------------------------------------

// String returns the 22-character base62 form.
func (id UUID) String() string {
	var out [EncodedLen]byte
	encodeBase62(id, &out)
	return string(out[:])
}

// Std returns the underlying google/uuid.UUID value. Use this to access
// the canonical hyphenated hex form (via Std().String()), version, or any
// other method provided by the uuid package.
func (id UUID) Std() uuid.UUID {
	return uuid.UUID(id)
}

// Bytes returns a copy of the 16-byte value.
func (id UUID) Bytes() []byte {
	b := make([]byte, Size)
	copy(b, id[:])
	return b
}

// IsNil reports whether id is the zero value.
func (id UUID) IsNil() bool {
	return id == Nil
}

// ---------------------------------------------------------------------------
// Standard library interfaces
// ---------------------------------------------------------------------------

// MarshalText implements encoding.TextMarshaler. Because encoding/json falls
// back to TextMarshaler, this also gives us JSON support for free: a UUID
// marshals as a JSON string containing the base62 form.
func (id UUID) MarshalText() ([]byte, error) {
	return []byte(id.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. Accepts any form Parse
// accepts.
func (id *UUID) UnmarshalText(data []byte) error {
	parsed, err := Parse(string(data))
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}

// MarshalBinary implements encoding.BinaryMarshaler.
func (id UUID) MarshalBinary() ([]byte, error) {
	return id.Bytes(), nil
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler.
func (id *UUID) UnmarshalBinary(data []byte) error {
	parsed, err := FromBytes(data)
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}

// Value implements driver.Valuer. Returns the 16-byte binary form so the
// database sees a native uuid with no text conversion on the wire.
func (id UUID) Value() (driver.Value, error) {
	return id.Bytes(), nil
}

// Scan implements sql.Scanner. Accepts a 16-byte []byte (native uuid from
// the driver), a string in any form Parse accepts, or a []byte containing
// the text form (some drivers return text as bytes).
func (id *UUID) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*id = Nil
		return nil
	case []byte:
		if len(v) == Size {
			copy(id[:], v)
			return nil
		}
		return id.UnmarshalText(v)
	case string:
		return id.UnmarshalText([]byte(v))
	default:
		return fmt.Errorf("uuid62: cannot scan %T into UUID", src)
	}
}

// ---------------------------------------------------------------------------
// Encoding internals
// ---------------------------------------------------------------------------

var errInvalidBase62 = errors.New("uuid62: invalid base62 character")
var errOverflow = errors.New("uuid62: value overflows 128 bits")

// encodeBase62 writes the 22-char base62 form of id into out. Operates by
// repeatedly dividing the 128-bit value by 62 in place, collecting the
// remainders as base62 digits from least significant to most significant.
func encodeBase62(id UUID, out *[EncodedLen]byte) {
	n := id // value copy; we mutate n as the running quotient
	for i := EncodedLen - 1; i >= 0; i-- {
		var rem uint
		for j := range Size {
			cur := uint(n[j]) | (rem << 8)
			n[j] = byte(cur / 62)
			rem = cur % 62
		}
		out[i] = base62Chars[rem]
	}
}

// decodeBase62 parses a 22-char base62 string into a UUID. Builds the value
// in place by iteratively multiplying the running result by 62 and adding
// the next digit.
func decodeBase62(s string) (UUID, error) {
	var n UUID
	for i := range EncodedLen {
		c := s[i]
		d := base62Index[c]
		if d < 0 {
			return Nil, fmt.Errorf("%w: %q at position %d", errInvalidBase62, c, i)
		}
		carry := uint(d)
		for j := Size - 1; j >= 0; j-- {
			v := uint(n[j])*62 + carry
			n[j] = byte(v)
			carry = v >> 8
		}
		if carry != 0 {
			return Nil, errOverflow
		}
	}
	return n, nil
}
