//go:build !cgo

package freeswitch

import "testing"

func TestStubSessionUnlockIdempotency(t *testing.T) {
	owned := &Session{
		uuid:  "owned-uuid",
		vars:  map[string]string{"caller_id_number": "2002"},
		owned: true,
		valid: true,
	}

	if !owned.IsValid() {
		t.Fatal("owned session should be valid before Unlock")
	}
	if got := owned.UUID(); got != "owned-uuid" {
		t.Fatalf("UUID() = %q, want %q", got, "owned-uuid")
	}
	if got, ok := owned.GetVariable("caller_id_number"); !ok || got != "2002" {
		t.Fatalf("GetVariable() = (%q, %v), want (%q, true)", got, ok, "2002")
	}

	owned.Unlock()
	if owned.IsValid() {
		t.Fatal("owned session should be invalid after Unlock")
	}
	if !owned.unlocked {
		t.Fatal("owned.unlocked = false, want true")
	}
	if got := owned.UUID(); got != "" {
		t.Fatalf("UUID() after Unlock = %q, want empty", got)
	}
	if got, ok := owned.GetVariable("caller_id_number"); ok || got != "" {
		t.Fatalf("GetVariable() after Unlock = (%q, %v), want (\"\", false)", got, ok)
	}

	// Second Unlock must be a safe idempotent no-op.
	owned.Unlock()

	borrowed := NewTestSession("borrowed-uuid", map[string]string{"caller_id_number": "3003"})
	borrowed.Unlock()
	if !borrowed.IsValid() {
		t.Fatal("borrowed session should remain valid after Unlock no-op")
	}
	if borrowed.unlocked {
		t.Fatal("borrowed.unlocked = true, want false")
	}
}
