package freeswitch

import "testing"

func expectPanic(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic, got none")
		}
	}()
	fn()
}

type stubModule struct{}

func (stubModule) Load() error { return nil }
func (stubModule) Runtime()    {}
func (stubModule) Shutdown()   {}

func TestRegister(t *testing.T) {
	registryMu.RLock()
	orig := module
	registryMu.RUnlock()

	t.Cleanup(func() {
		registryMu.Lock()
		module = orig
		registryMu.Unlock()
	})

	want := stubModule{}
	Register(want)
	if got := getModule(); got != want {
		t.Fatalf("getModule() = %v, want %v", got, want)
	}

	Register(nil)
	if got := getModule(); got != nil {
		t.Fatalf("getModule() after Register(nil) = %v, want nil", got)
	}
}

func TestRegisterAPI(t *testing.T) {
	noop := func(_ string, _ *Session, _ Stream) {}

	t.Run("success", func(t *testing.T) {
		const name = "test_register_success"
		t.Cleanup(func() {
			registryMu.Lock()
			delete(apiHandlers, name)
			registryMu.Unlock()
		})

		RegisterAPI(name, noop)
		fn, ok := lookupAPI(name)
		if !ok || fn == nil {
			t.Fatalf("lookupAPI(%q) = (%v, %v), want registered handler", name, fn, ok)
		}
	})

	t.Run("empty name panics", func(t *testing.T) {
		expectPanic(t, func() {
			RegisterAPI("", noop)
		})
	})

	t.Run("nil fn panics", func(t *testing.T) {
		expectPanic(t, func() {
			RegisterAPI("test_register_nil_fn", nil)
		})
	})

	t.Run("duplicate name panics", func(t *testing.T) {
		const name = "test_register_dup"
		t.Cleanup(func() {
			registryMu.Lock()
			delete(apiHandlers, name)
			registryMu.Unlock()
		})

		RegisterAPI(name, noop)
		expectPanic(t, func() {
			RegisterAPI(name, noop)
		})
	})
}

func TestSessionNilAndZeroSafety(t *testing.T) {
	var nilSess *Session
	if nilSess.IsValid() {
		t.Fatal("nil Session.IsValid() = true, want false")
	}
	if got := nilSess.UUID(); got != "" {
		t.Fatalf("nil Session.UUID() = %q, want empty", got)
	}
	if v, ok := nilSess.GetVariable("caller_id_number"); ok || v != "" {
		t.Fatalf("nil Session.GetVariable() = (%q, %v), want (\"\", false)", v, ok)
	}
	nilSess.Unlock()
	nilSess.Unlock()

	zeroSess := &Session{}
	if zeroSess.IsValid() {
		t.Fatal("zero Session.IsValid() = true, want false")
	}
	if got := zeroSess.UUID(); got != "" {
		t.Fatalf("zero Session.UUID() = %q, want empty", got)
	}
	if v, ok := zeroSess.GetVariable("caller_id_number"); ok || v != "" {
		t.Fatalf("zero Session.GetVariable() = (%q, %v), want (\"\", false)", v, ok)
	}
	zeroSess.Unlock()
	zeroSess.Unlock()
}
