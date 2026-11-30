// Package freeswitch contains all the FreeSWITCH↔Go plumbing (cgo, //export entry points,
// C shims) required to build this sample as a FreeSWITCH module. It is the only
// package in this project that uses cgo.
//
// This file (api.go) contains pure-Go types, interfaces, logger methods, and the
// thread-safe module/API handler registry so consumers and unit tests can compile
// with CGO_ENABLED=0 against stub.go when FreeSWITCH headers are unavailable.
package freeswitch

import (
	"fmt"
	"io"
	"sync"
)

// Module is the lifecycle interface a consumer (package main) implements and
// registers with Register().
type Module interface {
	// Load is called by FreeSWITCH when the module is loaded. Returning a non-nil
	// error (or panicking) logs the error, skips API registration, and returns
	// SWITCH_STATUS_NOUNLOAD so FreeSWITCH does not call dlclose() on the Go
	// c-shared library.
	Load() error
	// Runtime is called after the module has been loaded and is ready to run.
	Runtime()
	// Shutdown is called by FreeSWITCH when the module is being unloaded.
	// Note: because _ModuleLoad returns SWITCH_STATUS_NOUNLOAD (marking the module
	// permanent in FreeSWITCH via module->perm), FreeSWITCH skips calling Shutdown()
	// both on `unload` and during server shutdown.
	Shutdown()
}

// Stream writes output back to fs_cli or the FreeSWITCH API caller.
// It is only valid synchronously during an ApiFunc call.
// Output is text-oriented (formatted via C "%s"), so embedded NUL bytes (0x00)
// truncate the written string.
type Stream interface {
	io.Writer
	// Writef formats and writes a message to the stream.
	Writef(format string, a ...any)
}

// ApiFunc is the handler signature for FreeSWITCH API commands registered via RegisterAPI.
type ApiFunc func(cmd string, session *Session, stream Stream)

type logLevel int

const (
	logDebug logLevel = iota
	logInfo
	logNotice
	logWarning
	logError
)

// skipToPublicCaller skips: callerInfo (0), logOutput (1), Logger method (2) -> caller (3).
const skipToPublicCaller = 3

// Logger writes log lines through FreeSWITCH's logging system, attributing each
// message to the Go caller's file, function, and line number.
type Logger struct{}

// Log is the package-level FreeSWITCH logger.
var Log = Logger{}

// Debug logs messages with the DEBUG severity level.
func (Logger) Debug(format string, a ...any) {
	logOutput(logDebug, skipToPublicCaller, format, a...)
}

// Info logs messages with the INFO severity level.
func (Logger) Info(format string, a ...any) {
	logOutput(logInfo, skipToPublicCaller, format, a...)
}

// Notice logs messages with the NOTICE severity level.
func (Logger) Notice(format string, a ...any) {
	logOutput(logNotice, skipToPublicCaller, format, a...)
}

// Warning logs messages with the WARNING severity level.
func (Logger) Warning(format string, a ...any) {
	logOutput(logWarning, skipToPublicCaller, format, a...)
}

// Error logs messages with the ERROR severity level.
func (Logger) Error(format string, a ...any) {
	logOutput(logError, skipToPublicCaller, format, a...)
}

var (
	registryMu  sync.RWMutex
	module      Module
	apiHandlers = map[string]ApiFunc{}
)

// Register associates a Module implementation with the glue code. It must be called
// from an init() function in package main so that it runs before FreeSWITCH invokes
// any of the exported entry points.
func Register(m Module) {
	registryMu.Lock()
	defer registryMu.Unlock()
	module = m
}

// RegisterAPI associates a named FreeSWITCH API command (registered via SWITCH_ADD_API
// in freeswitch.c) with a Go handler. It panics if name is empty, fn is nil, or name
// is already registered. Must be called from init().
func RegisterAPI(name string, fn ApiFunc) {
	if name == "" {
		panic("freeswitch.RegisterAPI: empty command name")
	}
	if fn == nil {
		panic(fmt.Sprintf("freeswitch.RegisterAPI: nil handler for %q", name))
	}

	registryMu.Lock()
	defer registryMu.Unlock()
	if _, exists := apiHandlers[name]; exists {
		panic(fmt.Sprintf("freeswitch.RegisterAPI: duplicate handler for %q", name))
	}
	apiHandlers[name] = fn
}

func getModule() Module {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return module
}

func lookupAPI(name string) (ApiFunc, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	fn, ok := apiHandlers[name]
	return fn, ok
}
