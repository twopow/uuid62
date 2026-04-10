package uuid62

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// Known vectors — matched against the original math/big implementation so we
// catch any divergence in the faster in-place encoder.
var knownVectors = []struct {
	hex string
	b62 string
}{
	{"019d6908bc8c71aca33c16585d16be42", "032vbBwxOxoi5h6hiPCfPW"},
	{"019d6908c0637270a076f5044b5f554f", "032vbByVE0LDiaUdiFNZst"},
	{"00000000000000000000000000000000", "0000000000000000000000"},
	{"ffffffffffffffffffffffffffffffff", "7n42DGM5Tflk9n8mt7Fhc7"},
}

func TestKnownVectors(t *testing.T) {
	for _, tc := range knownVectors {
		t.Run(tc.hex, func(t *testing.T) {
			id, err := Parse(tc.hex)
			if err != nil {
				t.Fatalf("Parse(hex): %v", err)
			}
			if got := id.String(); got != tc.b62 {
				t.Errorf("encode: got %q, want %q", got, tc.b62)
			}

			id2, err := Parse(tc.b62)
			if err != nil {
				t.Fatalf("Parse(b62): %v", err)
			}
			if id2 != id {
				t.Errorf("decode mismatch: %x vs %x", id2, id)
			}
		})
	}
}

func TestAlwaysLen22(t *testing.T) {
	cases := []string{
		"00000000000000000000000000000000",
		"00000000000000000000000000000001",
		"000000000000000000000000000000ff",
		"019d6908bc8c71aca33c16585d16be42",
		"ffffffffffffffffffffffffffffffff",
	}
	for _, hex := range cases {
		id := MustParse(hex)
		if got := id.String(); len(got) != EncodedLen {
			t.Errorf("hex %s: length %d, want %d (%q)", hex, len(got), EncodedLen, got)
		}
	}
}

func TestRoundTripLive(t *testing.T) {
	for range 1000 {
		id := New()
		s := id.String()
		if len(s) != EncodedLen {
			t.Fatalf("bad length: %d", len(s))
		}
		id2, err := Parse(s)
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if id != id2 {
			t.Errorf("round trip failed: %x -> %q -> %x", id, s, id2)
		}
	}
}

func TestParseAllForms(t *testing.T) {
	id := MustParse("019d6908bc8c71aca33c16585d16be42")

	// 32-char hex
	if got := MustParse("019d6908bc8c71aca33c16585d16be42"); got != id {
		t.Error("32-char hex parse mismatch")
	}
	// 36-char dashed hex
	if got := MustParse("019d6908-bc8c-71ac-a33c-16585d16be42"); got != id {
		t.Error("36-char dashed hex parse mismatch")
	}
	// 22-char base62
	if got := MustParse("032vbBwxOxoi5h6hiPCfPW"); got != id {
		t.Error("22-char base62 parse mismatch")
	}
}

func TestParseErrors(t *testing.T) {
	cases := []string{
		"",          // empty
		"too short", // wrong length
		"this string is definitely too long for any of the accepted forms", // way too long
		"!!!!!!!!!!!!!!!!!!!!!!",               // 22 chars, invalid base62
		"019d6908bc8c71aca33c16585d16beZZ",     // 32 chars, invalid hex
		"019d6908_bc8c_71ac_a33c_16585d16be42", // 36 chars, wrong separator
		"ZZZZZZZZZZZZZZZZZZZZZZZ",              // 23 chars — bad length
	}
	for _, s := range cases {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", s)
		}
	}
}

func TestOverflowRejected(t *testing.T) {
	// '8' at position 0 would make the high bit overflow: 8 * 62^21 > 2^128.
	// The largest valid 22-char base62 starts with '7'.
	if _, err := Parse("8000000000000000000000"); err == nil {
		t.Error("expected overflow error")
	}
}

func TestZeroValue(t *testing.T) {
	var id UUID
	if !id.IsNil() {
		t.Error("zero value should be nil")
	}
	if got := id.String(); got != strings.Repeat("0", EncodedLen) {
		t.Errorf("zero encodes to %q, want 22 zeros", got)
	}
}

func TestUUIDInterop(t *testing.T) {
	id := MustParse("019d6908bc8c71aca33c16585d16be42")
	u := id.Std()
	want := "019d6908-bc8c-71ac-a33c-16585d16be42"
	if got := u.String(); got != want {
		t.Errorf("Std().String() = %q, want %q", got, want)
	}
	// Cast both directions
	if UUID(u) != id {
		t.Error("UUID(uuid.UUID(id)) != id")
	}
	// Parse the dashed form
	if MustParse(want) != id {
		t.Error("parse of dashed UUID form disagrees")
	}
}

func TestNewV4Bits(t *testing.T) {
	id := New()
	if id[6]>>4 != 0x4 {
		t.Errorf("version nibble = %x, want 4", id[6]>>4)
	}
	if id[8]&0xc0 != 0x80 {
		t.Errorf("variant bits = %x, want 10xxxxxx", id[8]&0xc0)
	}
}

func TestNewOrderedV7Bits(t *testing.T) {
	id := NewOrdered()
	if id[6]>>4 != 0x7 {
		t.Errorf("version nibble = %x, want 7", id[6]>>4)
	}
	if id[8]&0xc0 != 0x80 {
		t.Errorf("variant bits = %x, want 10xxxxxx", id[8]&0xc0)
	}
}

func TestNewOrderedMonotonic(t *testing.T) {
	// v7 IDs generated in order should sort in ascending string order
	// (since the timestamp is in the high bits and base62 preserves order
	// for same-length strings).
	var prev UUID
	for i := range 10 {
		id := NewOrdered()
		if i > 0 && bytes.Compare(id[:6], prev[:6]) < 0 {
			t.Errorf("timestamp went backwards: %x < %x", id[:6], prev[:6])
		}
		prev = id
	}
}

func TestTextMarshal(t *testing.T) {
	id := MustParse("019d6908bc8c71aca33c16585d16be42")
	b, err := id.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText: %v", err)
	}
	if string(b) != "032vbBwxOxoi5h6hiPCfPW" {
		t.Errorf("MarshalText = %q", b)
	}

	var id2 UUID
	if err := id2.UnmarshalText(b); err != nil {
		t.Fatalf("UnmarshalText: %v", err)
	}
	if id2 != id {
		t.Error("text round trip mismatch")
	}
}

func TestBinaryMarshal(t *testing.T) {
	id := New()
	b, err := id.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	if len(b) != Size {
		t.Errorf("binary length = %d, want %d", len(b), Size)
	}
	var id2 UUID
	if err := id2.UnmarshalBinary(b); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}
	if id2 != id {
		t.Error("binary round trip mismatch")
	}
}

func TestJSON(t *testing.T) {
	type wrapper struct {
		ID UUID `json:"id"`
	}
	in := wrapper{ID: MustParse("019d6908bc8c71aca33c16585d16be42")}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	want := `{"id":"032vbBwxOxoi5h6hiPCfPW"}`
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

func TestSQLScanValue(t *testing.T) {
	id := MustParse("019d6908bc8c71aca33c16585d16be42")

	// Value should produce a []byte of length 16
	v, err := id.Value()
	if err != nil {
		t.Fatalf("Value: %v", err)
	}
	raw, ok := v.([]byte)
	if !ok || len(raw) != Size {
		t.Fatalf("Value returned %T len=%d, want []byte len=16", v, len(raw))
	}

	// Scan the binary form back
	var id2 UUID
	if err := id2.Scan(raw); err != nil {
		t.Fatalf("Scan(binary): %v", err)
	}
	if id2 != id {
		t.Error("Scan binary mismatch")
	}

	// Scan the base62 text form
	var id3 UUID
	if err := id3.Scan("032vbBwxOxoi5h6hiPCfPW"); err != nil {
		t.Fatalf("Scan(string): %v", err)
	}
	if id3 != id {
		t.Error("Scan string mismatch")
	}

	// Scan nil
	var id4 UUID = id // start non-nil
	if err := id4.Scan(nil); err != nil {
		t.Fatalf("Scan(nil): %v", err)
	}
	if !id4.IsNil() {
		t.Error("Scan(nil) did not produce zero value")
	}
}

func BenchmarkEncode(b *testing.B) {
	id := New()
	b.ResetTimer()
	for b.Loop() {
		_ = id.String()
	}
}

func BenchmarkDecode(b *testing.B) {
	s := New().String()
	b.ResetTimer()
	for b.Loop() {
		_, _ = Parse(s)
	}
}

func BenchmarkNew(b *testing.B) {
	for b.Loop() {
		_ = New()
	}
}

func BenchmarkNewOrdered(b *testing.B) {
	for b.Loop() {
		_ = NewOrdered()
	}
}
