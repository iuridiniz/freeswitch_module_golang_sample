//go:build !cgo

package freeswitch

import "sync"

// Session is a pure-Go stub of the FreeSWITCH session wrapper used when building
// or running unit tests without cgo (CGO_ENABLED=0).
type Session struct {
	mu       sync.RWMutex
	uuid     string
	vars     map[string]string
	owned    bool
	unlocked bool
	valid    bool
}

// NewTestSession constructs a borrowed Session stub for unit tests running with CGO_ENABLED=0.
func NewTestSession(uuid string, vars map[string]string) *Session {
	var copied map[string]string
	if vars != nil {
		copied = make(map[string]string, len(vars))
		for k, v := range vars {
			copied[k] = v
		}
	}
	return &Session{
		uuid:  uuid,
		vars:  copied,
		valid: true,
	}
}

// LocateSession returns nil, false in the non-cgo stub.
func LocateSession(_ string) (*Session, bool) {
	return nil, false
}

// IsValid reports whether the session is non-nil and has not been unlocked.
func (s *Session) IsValid() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.valid && !s.unlocked
}

// Unlock releases an owned session lock. It is nil-safe, idempotent, and a no-op
// for borrowed or zero-value sessions.
func (s *Session) Unlock() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.owned && !s.unlocked {
		s.unlocked = true
		s.valid = false
	}
}

// UUID returns the stub session's UUID, or "" if nil or unlocked.
func (s *Session) UUID() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.valid || s.unlocked {
		return ""
	}
	return s.uuid
}

// GetVariable looks up a channel variable in the stub session.
func (s *Session) GetVariable(name string) (string, bool) {
	if s == nil || name == "" {
		return "", false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.valid || s.unlocked || s.vars == nil {
		return "", false
	}
	v, ok := s.vars[name]
	return v, ok
}

func logOutput(_ logLevel, _ int, _ string, _ ...any) {}
