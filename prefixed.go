package uuid62

import (
	"database/sql/driver"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// Prefixer is the interface that tag types implement to associate a string
// prefix with a [Prefixed] UUID. The tag type should be a zero-sized struct:
//
//	type customerTag struct{}
//	func (customerTag) Prefix() string { return "cus" }
//
//	type CustomerID = uuid62.Prefixed[customerTag]
type Prefixer interface {
	Prefix() string
}

// Prefixed is a UUID tagged with a compile-time prefix. It renders as
// "prefix_base62" (e.g. "cus_032vbBwxOxoi5h6hiPCfPW") and provides the
// same type-safety guarantees as a distinct named type: a Prefixed[A] cannot
// be assigned to a Prefixed[B] without an explicit conversion.
//
// The underlying storage is identical to [UUID] — 16 bytes, no prefix on
// disk. The prefix exists only in the text representation.
type Prefixed[P Prefixer] UUID

// prefix returns the prefix string for this type parameter. The separator
// "_" is not included.
func prefix[P Prefixer]() string {
	var p P
	return p.Prefix()
}

// ---------------------------------------------------------------------------
// Constructors
// ---------------------------------------------------------------------------

// NewPrefixed returns a random (version 4) prefixed UUID.
func NewPrefixed[P Prefixer]() Prefixed[P] {
	return Prefixed[P](uuid.New())
}

// NewOrderedPrefixed returns a time-ordered (version 7) prefixed UUID.
func NewOrderedPrefixed[P Prefixer]() Prefixed[P] {
	return Prefixed[P](uuid.Must(uuid.NewV7()))
}

// ParsePrefixed parses a prefixed UUID. It accepts:
//   - "prefix_base62" (e.g. "cus_032vbBwxOxoi5h6hiPCfPW")
//   - bare 22-char base62
//   - any hex form accepted by google/uuid.Parse
//
// If the input has a prefix, it must match the tag type's prefix.
func ParsePrefixed[P Prefixer](s string) (Prefixed[P], error) {
	s = strings.TrimPrefix(s, prefix[P]()+"_")
	u, err := Parse(s)
	if err != nil {
		return Prefixed[P]{}, err
	}
	return Prefixed[P](u), nil
}

// MustParsePrefixed is like ParsePrefixed but panics on error.
func MustParsePrefixed[P Prefixer](s string) Prefixed[P] {
	id, err := ParsePrefixed[P](s)
	if err != nil {
		panic(err)
	}
	return id
}

// ---------------------------------------------------------------------------
// Methods
// ---------------------------------------------------------------------------

// New returns a random (version 4) prefixed UUID of the same type.
// The receiver value is ignored; only its type is used.
func (Prefixed[P]) New() Prefixed[P] { return NewPrefixed[P]() }

// NewOrdered returns a time-ordered (version 7) prefixed UUID of the same type.
// The receiver value is ignored; only its type is used.
func (Prefixed[P]) NewOrdered() Prefixed[P] { return NewOrderedPrefixed[P]() }

// String returns the prefixed base62 form (e.g. "cus_032vbBwxOxoi5h6hiPCfPW").
func (id Prefixed[P]) String() string {
	return prefix[P]() + "_" + UUID(id).String()
}

// Bare returns the underlying [UUID] without the prefix.
func (id Prefixed[P]) Bare() UUID {
	return UUID(id)
}

// Std returns the underlying google/uuid.UUID value.
func (id Prefixed[P]) Std() uuid.UUID {
	return uuid.UUID(id)
}

// Bytes returns a copy of the 16-byte value.
func (id Prefixed[P]) Bytes() []byte {
	return UUID(id).Bytes()
}

// IsNil reports whether id is the zero value.
func (id Prefixed[P]) IsNil() bool {
	return UUID(id).IsNil()
}

// ---------------------------------------------------------------------------
// Standard library interfaces
// ---------------------------------------------------------------------------

// MarshalText implements encoding.TextMarshaler. Outputs the prefixed form.
func (id Prefixed[P]) MarshalText() ([]byte, error) {
	return []byte(id.String()), nil
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (id *Prefixed[P]) UnmarshalText(data []byte) error {
	parsed, err := ParsePrefixed[P](string(data))
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}

// MarshalBinary implements encoding.BinaryMarshaler.
func (id Prefixed[P]) MarshalBinary() ([]byte, error) {
	return id.Bytes(), nil
}

// UnmarshalBinary implements encoding.BinaryUnmarshaler.
func (id *Prefixed[P]) UnmarshalBinary(data []byte) error {
	u, err := FromBytes(data)
	if err != nil {
		return err
	}
	*id = Prefixed[P](u)
	return nil
}

// Value implements driver.Valuer. Returns the raw 16-byte form — the prefix
// is never stored in the database.
func (id Prefixed[P]) Value() (driver.Value, error) {
	return id.Bytes(), nil
}

// Scan implements sql.Scanner.
func (id *Prefixed[P]) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*id = Prefixed[P]{}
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
		return fmt.Errorf("uuid62: cannot scan %T into Prefixed UUID", src)
	}
}
