// Package freeswitch contains all the FreeSWITCH↔Go plumbing (cgo, //export entry points,
// C shims) required to build this sample as a FreeSWITCH module. It is the only
// package in this project that uses cgo.
//
// Interaction with FreeSWITCH:
//   - The package uses cgo to interface with FreeSWITCH's C API.
//   - Exported C functions (_ModuleLoad, _ModuleRuntime, _ModuleShutdown, _ModuleApiHandler)
//     serve as entry points for FreeSWITCH to call into Go, via freeswitch.c.
//   - Register() registers the module lifecycle implementation (Load/Runtime/Shutdown).
//   - RegisterAPI() binds named FreeSWITCH API commands (registered in freeswitch.c via
//     SWITCH_ADD_API) to Go handlers.
//   - Stream, Session, and Log provide safe Go wrappers over FreeSWITCH's C APIs.
//
// Consumers (package main) implement the Module interface and call Register() / RegisterAPI()
// from an init() function; Go guarantees all package init() functions run at dlopen time,
// before FreeSWITCH calls any exported entry point.
package freeswitch

/*
#include "freeswitch.h"
*/
import "C"
import (
	"fmt"
	"runtime"
	"strings"
	"unsafe"
)

// Stream wraps a FreeSWITCH stream handle used to write output back to fs_cli
// or the API caller. It is only valid synchronously during an ApiFunc call.
type Stream struct {
	c *C.switch_stream_handle_t
}

// Write sends a formatted message to the FreeSWITCH stream.
//
// Uses zero-C-allocation strings: appends a NUL terminator on the Go side and passes
// a pointer to the Go string's backing array to C, avoiding malloc/free round trips.
// This is safe because _stream_write_function formats the string synchronously into
// the stream's buffer (does not retain the pointer after the call returns); cgo
// ensures the Go string is kept alive and unmoved for the duration of the C call.
func (s Stream) Write(format string, a ...interface{}) {
	if s.c == nil {
		return
	}
	msg := fmt.Sprintf(format, a...) + "\x00"
	C._stream_write_function(s.c, (*C.char)(unsafe.Pointer(unsafe.StringData(msg))))
}

// Session wraps a FreeSWITCH core session pointer.
//
// When obtained via LocateSession, it holds a read lock that MUST be released
// via Unlock() exactly once (typically via defer). When received as a parameter
// in an ApiFunc handler, the session is borrowed from FreeSWITCH's caller and
// must not be unlocked by the handler (Unlock is a safe no-op for borrowed/zero Sessions).
type Session struct {
	c     *C.switch_core_session_t
	owned bool
}

// LocateSession finds a session by channel UUID. It returns ok=false (and a
// zero-value Session) if no session matches the uuid.
func LocateSession(uuid string) (Session, bool) {
	uuidNull := uuid + "\x00"
	c := C._session_locate((*C.char)(unsafe.Pointer(unsafe.StringData(uuidNull))))
	if c == nil {
		return Session{}, false
	}
	return Session{c: c, owned: true}, true
}

// Unlock releases the read lock taken by LocateSession. It is a no-op for
// zero-value or borrowed Sessions (such as the one passed to ApiFunc handlers).
func (s Session) Unlock() {
	if s.c != nil && s.owned {
		C._session_unlock(s.c)
	}
}

// Logger writes log lines through FreeSWITCH's logging system, attributing each
// message to the Go caller's file, function, and line number.
type Logger struct{}

// Log is the package-level FreeSWITCH logger.
var Log = Logger{}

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

// logAt formats msg and hands it to _log_on_channel at the given FreeSWITCH severity
// level, attributing the log line to the real Go caller (skip frames up the stack).
//
// Uses zero-C-allocation strings: appends a NUL terminator and passes pointers
// to Go string backing arrays to C, avoiding malloc/free round trips. This is safe
// because _log_on_channel formats the message synchronously (does not retain the
// pointers after the call returns); cgo ensures each string is kept alive and
// unmoved for the duration of the C call.
func logAt(level C.switch_log_level_t, skip int, format string, a ...interface{}) {
	msg := fmt.Sprintf(format, a...) + "\x00"
	file, fn, line := callerInfo(skip)
	fileNull := file + "\x00"
	fnNull := fn + "\x00"

	C._log_on_channel(
		level,
		(*C.char)(unsafe.Pointer(unsafe.StringData(fileNull))),
		(*C.char)(unsafe.Pointer(unsafe.StringData(fnNull))),
		C.int(line),
		(*C.char)(unsafe.Pointer(unsafe.StringData(msg))),
	)
}

// skipToPublicCaller skips: callerInfo (0), logAt (1), Logger method (2) -> caller (3).
const skipToPublicCaller = 3

// Debug logs messages with the DEBUG severity level.
func (Logger) Debug(format string, a ...interface{}) {
	logAt(C.SWITCH_LOG_DEBUG, skipToPublicCaller, format, a...)
}

// Info logs messages with the INFO severity level.
func (Logger) Info(format string, a ...interface{}) {
	logAt(C.SWITCH_LOG_INFO, skipToPublicCaller, format, a...)
}

// Notice logs messages with the NOTICE severity level.
func (Logger) Notice(format string, a ...interface{}) {
	logAt(C.SWITCH_LOG_NOTICE, skipToPublicCaller, format, a...)
}

// Warning logs messages with the WARNING severity level.
func (Logger) Warning(format string, a ...interface{}) {
	logAt(C.SWITCH_LOG_WARNING, skipToPublicCaller, format, a...)
}

// Error logs messages with the ERROR severity level.
func (Logger) Error(format string, a ...interface{}) {
	logAt(C.SWITCH_LOG_ERROR, skipToPublicCaller, format, a...)
}

// Module is the lifecycle interface a consumer (package main) implements and
// registers with Register().
type Module interface {
	// Load is called by FreeSWITCH when the module is loaded.
	Load()
	// Runtime is called after the module has been loaded and is ready to run.
	Runtime()
	// Shutdown is called by FreeSWITCH when the module is being unloaded.
	// Note: because _ModuleLoad returns SWITCH_STATUS_NOUNLOAD (marking the module
	// permanent in FreeSWITCH via module->perm), FreeSWITCH skips calling Shutdown()
	// both on `unload` and during server shutdown.
	Shutdown()
}

// ApiFunc is the handler signature for FreeSWITCH API commands registered via RegisterAPI.
type ApiFunc func(cmd string, session Session, stream Stream)

// module holds the Module implementation registered by package main.
var module Module

// apiHandlers maps FreeSWITCH API command names to Go handlers registered via RegisterAPI.
var apiHandlers = map[string]ApiFunc{}

// Register associates a Module implementation with the glue code. It must be called
// from an init() function in package main so that it runs before FreeSWITCH invokes
// any of the exported entry points below.
func Register(m Module) {
	module = m
}

// RegisterAPI associates a named FreeSWITCH API command (registered via SWITCH_ADD_API
// in freeswitch.c) with a Go handler. Must be called from init().
func RegisterAPI(name string, fn ApiFunc) {
	if fn != nil {
		apiHandlers[name] = fn
	}
}

// _ModuleLoad is called by FreeSWITCH when the module is loaded.
// Due to a Go limitation (https://github.com/golang/go/issues/11100), Go shared
// libraries cannot be safely unloaded via dlclose(), so this always returns
// SWITCH_STATUS_NOUNLOAD to prevent FreeSWITCH from attempting to unload the module.
//
//export _ModuleLoad
func _ModuleLoad(_ *C.switch_loadable_module_interface_t) C.switch_status_t {
	if module != nil {
		module.Load()
	}
	return C.SWITCH_STATUS_NOUNLOAD
}

// _ModuleRuntime is called by FreeSWITCH after the module has been loaded and is ready to run.
// Returning SWITCH_STATUS_TERM tells FreeSWITCH the runtime thread has finished.
//
//export _ModuleRuntime
func _ModuleRuntime() C.switch_status_t {
	if module != nil {
		module.Runtime()
	}
	return C.SWITCH_STATUS_TERM
}

// _ModuleShutdown is called by FreeSWITCH when the module is being unloaded.
// Because Go shared libraries cannot be safely unloaded via dlclose(), this
// returns SWITCH_STATUS_NOUNLOAD as defense-in-depth alongside _ModuleLoad.
//
//export _ModuleShutdown
func _ModuleShutdown() C.switch_status_t {
	if module != nil {
		module.Shutdown()
	}
	return C.SWITCH_STATUS_NOUNLOAD
}

// _ModuleApiHandler dispatches a named FreeSWITCH API command (e.g. "hello",
// "hello_log", "hello_session") to the Go handler registered with RegisterAPI.
//
//export _ModuleApiHandler
func _ModuleApiHandler(cName *C.cchar_t, cCmd *C.cchar_t, cSession *C.switch_core_session_t, cStream *C.switch_stream_handle_t) C.switch_status_t {
	name := C.GoString(cName)
	fn, ok := apiHandlers[name]
	if !ok {
		Log.Warning("no Go handler registered for API command %q\n", name)
		return C.SWITCH_STATUS_FALSE
	}

	cmd := strings.TrimSpace(C.GoString(cCmd))
	stream := Stream{c: cStream}
	session := Session{c: cSession}
	fn(cmd, session, stream)

	return C.SWITCH_STATUS_SUCCESS
}
