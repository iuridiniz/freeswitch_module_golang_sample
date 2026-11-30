//go:build cgo

package freeswitch

/*
#include "freeswitch.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"unsafe"
)

// cStream wraps a FreeSWITCH stream handle used to write output back to fs_cli
// or the API caller. It is only valid synchronously during an ApiFunc call.
type cStream struct {
	c *C.switch_stream_handle_t
}

// Write implements io.Writer by forwarding bytes to the FreeSWITCH stream.
// Output is text-oriented (formatted via C "%s"), so embedded NUL bytes (0x00)
// truncate the written string.
func (s cStream) Write(p []byte) (int, error) {
	if s.c == nil {
		return 0, errors.New("freeswitch: nil stream")
	}
	if len(p) == 0 {
		return 0, nil
	}
	if err := s.writeString(string(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Writef formats and sends a message to the FreeSWITCH stream.
func (s cStream) Writef(format string, a ...any) {
	if s.c == nil {
		return
	}
	_ = s.writeString(fmt.Sprintf(format, a...))
}

// writeString passes a NUL-terminated Go string backing pointer directly to C
// (zero-C-allocation). Safe because _stream_write_function copies the text
// synchronously into the stream buffer without retaining the pointer, and cgo
// pins the Go string for the duration of the C call.
func (s cStream) writeString(msg string) error {
	msgNull := msg + "\x00"
	status := C._stream_write_function(s.c, (*C.char)(unsafe.Pointer(unsafe.StringData(msgNull))))
	if status != C.SWITCH_STATUS_SUCCESS {
		return fmt.Errorf("freeswitch: stream write failed (status %d)", status)
	}
	return nil
}

// Session wraps a FreeSWITCH core session pointer.
//
// When obtained via LocateSession, it holds a read lock that MUST be released
// via Unlock() (typically via defer). When received as a parameter in an ApiFunc
// handler, the session is borrowed from FreeSWITCH's caller and must not be
// unlocked by the handler (Unlock is a safe no-op for borrowed/nil Sessions).
type Session struct {
	mu    sync.RWMutex
	c     *C.switch_core_session_t
	owned bool
}

// LocateSession finds a session by channel UUID. It returns ok=false (and nil)
// if no session matches the uuid.
func LocateSession(uuid string) (*Session, bool) {
	if uuid == "" {
		return nil, false
	}
	uuidNull := uuid + "\x00"
	c := C._session_locate((*C.char)(unsafe.Pointer(unsafe.StringData(uuidNull))))
	if c == nil {
		return nil, false
	}
	return &Session{c: c, owned: true}, true
}

// IsValid reports whether the session is non-nil and holds a valid underlying
// FreeSWITCH session pointer (i.e. has not been unlocked).
func (s *Session) IsValid() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.c != nil
}

// Unlock releases the read lock taken by LocateSession. It is nil-safe,
// idempotent across repeated calls, and a no-op for borrowed or zero-value Sessions.
func (s *Session) Unlock() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.owned && s.c != nil {
		C._session_unlock(s.c)
		s.c = nil
		s.owned = false
	}
}

// UUID returns the channel UUID of the session, or "" if s is nil or unlocked.
func (s *Session) UUID() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.c == nil {
		return ""
	}
	uuid := C._session_get_uuid(s.c)
	if uuid == nil {
		return ""
	}
	return C.GoString(uuid)
}

// GetVariable looks up a channel variable by name on the session's channel.
// Uses zero-C-allocation for name. Returns ("", false) if s is nil, unlocked,
// name is empty, or the variable is unset.
func (s *Session) GetVariable(name string) (string, bool) {
	if s == nil || name == "" {
		return "", false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.c == nil {
		return "", false
	}
	nameNull := name + "\x00"
	val := C._session_get_variable(s.c, (*C.char)(unsafe.Pointer(unsafe.StringData(nameNull))))
	if val == nil {
		return "", false
	}
	return C.GoString(val), true
}

// callerInfo returns the file, function name, and line number of the caller,
// skip frames up the stack (skip=1 targets callerInfo's direct caller).
func callerInfo(skip int) (file, fn string, line int) {
	pc, file, line, ok := runtime.Caller(skip)
	if !ok {
		return "", "", 0
	}
	if f := runtime.FuncForPC(pc); f != nil {
		fn = f.Name()
	}
	return file, fn, line
}

func toCSwitchLogLevel(level logLevel) C.switch_log_level_t {
	switch level {
	case logDebug:
		return C.SWITCH_LOG_DEBUG
	case logInfo:
		return C.SWITCH_LOG_INFO
	case logNotice:
		return C.SWITCH_LOG_NOTICE
	case logWarning:
		return C.SWITCH_LOG_WARNING
	case logError:
		return C.SWITCH_LOG_ERROR
	default:
		return C.SWITCH_LOG_INFO
	}
}

// logOutput formats msg and hands it to _log_on_channel at the given FreeSWITCH
// severity level, attributing the log line to the real Go caller (skip frames up
// the stack). Uses zero-C-allocation strings via unsafe.StringData.
func logOutput(level logLevel, skip int, format string, a ...any) {
	msg := fmt.Sprintf(format, a...) + "\x00"
	file, fn, line := callerInfo(skip)
	fileNull := file + "\x00"
	fnNull := fn + "\x00"

	C._log_on_channel(
		toCSwitchLogLevel(level),
		(*C.char)(unsafe.Pointer(unsafe.StringData(fileNull))),
		(*C.char)(unsafe.Pointer(unsafe.StringData(fnNull))),
		C.int(line),
		(*C.char)(unsafe.Pointer(unsafe.StringData(msg))),
	)
}

// _ModuleLoad is called by FreeSWITCH when the module is loaded.
// Due to a Go limitation (https://github.com/golang/go/issues/11100), Go shared
// libraries cannot be safely unloaded via dlclose(), so on success this returns
// SWITCH_STATUS_NOUNLOAD to prevent FreeSWITCH from attempting to unload the module.
//
//export _ModuleLoad
func _ModuleLoad(_ *C.switch_loadable_module_interface_t) (status C.switch_status_t) {
	defer func() {
		if r := recover(); r != nil {
			Log.Error("panic in Module.Load: %v\n%s", r, debug.Stack())
			status = C.SWITCH_STATUS_GENERR
		}
	}()

	if m := getModule(); m != nil {
		if err := m.Load(); err != nil {
			Log.Error("Module.Load failed: %v\n", err)
			return C.SWITCH_STATUS_GENERR
		}
	}
	return C.SWITCH_STATUS_NOUNLOAD
}

// _ModuleRuntime is called by FreeSWITCH after the module has been loaded and is ready to run.
// Returning SWITCH_STATUS_TERM tells FreeSWITCH the runtime thread has finished.
//
//export _ModuleRuntime
func _ModuleRuntime() (status C.switch_status_t) {
	defer func() {
		if r := recover(); r != nil {
			Log.Error("panic in Module.Runtime: %v\n%s", r, debug.Stack())
			status = C.SWITCH_STATUS_TERM
		}
	}()

	if m := getModule(); m != nil {
		m.Runtime()
	}
	return C.SWITCH_STATUS_TERM
}

// _ModuleShutdown is called by FreeSWITCH when the module is being unloaded.
// Because Go shared libraries cannot be safely unloaded via dlclose(), this
// returns SWITCH_STATUS_NOUNLOAD as defense-in-depth alongside _ModuleLoad.
//
//export _ModuleShutdown
func _ModuleShutdown() (status C.switch_status_t) {
	defer func() {
		if r := recover(); r != nil {
			Log.Error("panic in Module.Shutdown: %v\n%s", r, debug.Stack())
			status = C.SWITCH_STATUS_NOUNLOAD
		}
	}()

	if m := getModule(); m != nil {
		m.Shutdown()
	}
	return C.SWITCH_STATUS_NOUNLOAD
}

// _ModuleApiHandler dispatches a named FreeSWITCH API command (e.g. "hello",
// "hello_log", "hello_session") to the Go handler registered with RegisterAPI.
//
//export _ModuleApiHandler
func _ModuleApiHandler(cName *C.cchar_t, cCmd *C.cchar_t, cSession *C.switch_core_session_t, cStreamHandle *C.switch_stream_handle_t) (status C.switch_status_t) {
	stream := cStream{c: cStreamHandle}
	defer func() {
		if r := recover(); r != nil {
			Log.Error("panic in API handler: %v\n%s", r, debug.Stack())
			stream.Writef("-ERR internal error\n")
			status = C.SWITCH_STATUS_FALSE
		}
	}()

	name := C.GoString(cName)
	fn, ok := lookupAPI(name)
	if !ok {
		Log.Warning("no Go handler registered for API command %q\n", name)
		stream.Writef("-ERR no Go handler registered for %q\n", name)
		return C.SWITCH_STATUS_FALSE
	}

	cmd := strings.TrimSpace(C.GoString(cCmd))
	var session *Session
	if cSession != nil {
		session = &Session{c: cSession}
	}
	fn(cmd, session, stream)

	return C.SWITCH_STATUS_SUCCESS
}
