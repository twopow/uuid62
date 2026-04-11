package uuid62

import (
	"encoding/json"
	"strings"
	"testing"
)

// Test tag types

type customerTag struct{}

func (customerTag) Prefix() string { return "cus" }

type eventTag struct{}

func (eventTag) Prefix() string { return "evt" }

// Type aliases for readability
type CustomerID = Prefixed[customerTag]
type EventID = Prefixed[eventTag]

func TestPrefixedString(t *testing.T) {
	id := NewPrefixed[customerTag]()
	s := id.String()
	if !strings.HasPrefix(s, "cus_") {
		t.Errorf("got %q, want cus_ prefix", s)
	}
	// base62 part should be 22 chars
	parts := strings.SplitN(s, "_", 2)
	if len(parts) != 2 || len(parts[1]) != EncodedLen {
		t.Errorf("bad format: %q", s)
	}
}

func TestPrefixedParseForms(t *testing.T) {
	id := NewPrefixed[customerTag]()
	b62 := id.String() // "cus_..."

	// Parse prefixed form
	id2, err := ParsePrefixed[customerTag](b62)
	if err != nil {
		t.Fatalf("parse prefixed: %v", err)
	}
	if id != id2 {
		t.Error("prefixed round trip mismatch")
	}

	// Parse bare base62
	bare := id.Bare().String()
	id3, err := ParsePrefixed[customerTag](bare)
	if err != nil {
		t.Fatalf("parse bare: %v", err)
	}
	if id != id3 {
		t.Error("bare round trip mismatch")
	}

	// Parse dashed hex
	hex := id.Std().String()
	id4, err := ParsePrefixed[customerTag](hex)
	if err != nil {
		t.Fatalf("parse hex: %v", err)
	}
	if id != id4 {
		t.Error("hex round trip mismatch")
	}
}

func TestPrefixedOrdered(t *testing.T) {
	id := NewOrderedPrefixed[eventTag]()
	s := id.String()
	if !strings.HasPrefix(s, "evt_") {
		t.Errorf("got %q, want evt_ prefix", s)
	}
	// v7 bits
	if id[6]>>4 != 0x7 {
		t.Errorf("version nibble = %x, want 7", id[6]>>4)
	}
}

func TestPrefixedMethodNew(t *testing.T) {
	var zero CustomerID
	id := zero.New()
	if id.IsNil() {
		t.Error("New() returned nil UUID")
	}
	if !strings.HasPrefix(id.String(), "cus_") {
		t.Errorf("got %q, want cus_ prefix", id.String())
	}
	// Two calls should produce distinct values
	a, b := zero.New(), zero.New()
	if a == b {
		t.Error("New() returned the same value twice")
	}
}

func TestPrefixedMethodNewOrdered(t *testing.T) {
	var zero EventID
	id := zero.NewOrdered()
	if id.IsNil() {
		t.Error("NewOrdered() returned nil UUID")
	}
	if !strings.HasPrefix(id.String(), "evt_") {
		t.Errorf("got %q, want evt_ prefix", id.String())
	}
	// v7 bits
	if id[6]>>4 != 0x7 {
		t.Errorf("version nibble = %x, want 7", id[6]>>4)
	}
}

func TestPrefixedJSON(t *testing.T) {
	type wrapper struct {
		ID CustomerID `json:"id"`
	}
	in := wrapper{ID: MustParsePrefixed[customerTag]("cus_032vbBwxOxoi5h6hiPCfPW")}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	want := `{"id":"cus_032vbBwxOxoi5h6hiPCfPW"}`
	if string(data) != want {
		t.Errorf("json = %s, want %s", data, want)
	}
	var out wrapper
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if out.ID != in.ID {
		t.Error("json round trip mismatch")
	}
}

func TestPrefixedScanValue(t *testing.T) {
	id := NewPrefixed[customerTag]()

	// Value returns raw 16 bytes (no prefix in DB)
	v, err := id.Value()
	if err != nil {
		t.Fatalf("Value: %v", err)
	}
	raw, ok := v.([]byte)
	if !ok || len(raw) != Size {
		t.Fatalf("Value returned %T len=%d", v, len(raw))
	}

	// Scan binary back
	var id2 CustomerID
	if err := id2.Scan(raw); err != nil {
		t.Fatalf("Scan(binary): %v", err)
	}
	if id != id2 {
		t.Error("Scan binary mismatch")
	}

	// Scan prefixed string
	var id3 CustomerID
	if err := id3.Scan(id.String()); err != nil {
		t.Fatalf("Scan(string): %v", err)
	}
	if id != id3 {
		t.Error("Scan string mismatch")
	}

	// Scan nil
	var id4 CustomerID = id
	if err := id4.Scan(nil); err != nil {
		t.Fatalf("Scan(nil): %v", err)
	}
	if !id4.IsNil() {
		t.Error("Scan(nil) did not produce zero value")
	}
}

func TestPrefixedBareInterop(t *testing.T) {
	id := NewPrefixed[customerTag]()
	bare := id.Bare()

	// Bare UUID should encode without prefix
	if strings.Contains(bare.String(), "_") {
		t.Errorf("bare should not have prefix: %q", bare.String())
	}

	// Round-trip through Bare and back
	restored := Prefixed[customerTag](bare)
	if restored != id {
		t.Error("Bare → Prefixed round trip mismatch")
	}
}

func TestPrefixedZeroValue(t *testing.T) {
	var id CustomerID
	if !id.IsNil() {
		t.Error("zero value should be nil")
	}
	if got := id.String(); got != "cus_"+strings.Repeat("0", EncodedLen) {
		t.Errorf("zero = %q", got)
	}
}

func TestPrefixedKnownVector(t *testing.T) {
	// Same known vector as the UUID tests, just with prefix
	id := MustParsePrefixed[customerTag]("019d6908bc8c71aca33c16585d16be42")
	want := "cus_032vbBwxOxoi5h6hiPCfPW"
	if got := id.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func BenchmarkPrefixedEncode(b *testing.B) {
	id := NewPrefixed[customerTag]()
	b.ResetTimer()
	for b.Loop() {
		_ = id.String()
	}
}

func BenchmarkPrefixedDecode(b *testing.B) {
	s := NewPrefixed[customerTag]().String()
	b.ResetTimer()
	for b.Loop() {
		_, _ = ParsePrefixed[customerTag](s)
	}
}
