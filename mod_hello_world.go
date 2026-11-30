// This file implements a sample FreeSWITCH module in Go.
// It logs lifecycle events (Load, Runtime) and registers three example API commands
// (`hello`, `hello_log`, and `hello_session`) to demonstrate stream output, logging
// severity levels, and session lookup/inspection.
//
// All FreeSWITCH↔Go plumbing (cgo, //export entry points, C shims) lives in the
// freeswitch package; this file contains only pure Go module logic with no
// dependency on cgo. To build your own module from this sample, replace the
// handlers here and update the module/API definitions as described in README.md.
package main

import (
	"fmt"

	"example.com/freeswitch_mod_hello_world/freeswitch"
)

// helloModule implements freeswitch.Module for this sample's lifecycle hooks.
type helloModule struct{}

func init() {
	freeswitch.Register(helloModule{})
	freeswitch.RegisterAPI("hello", helloHandler)
	freeswitch.RegisterAPI("hello_log", helloLogHandler)
	freeswitch.RegisterAPI("hello_session", helloSessionHandler)
}

func main() {} // No-op: required by -buildmode=c-shared, never called directly by FreeSWITCH.

// Load is called when the module is loaded by FreeSWITCH.
func (helloModule) Load() error {
	freeswitch.Log.Notice("Hello World!\n")
	return nil
}

// Runtime is called in a dedicated FreeSWITCH thread after the module loads.
// Omit _wrap_runtime (pass NULL in SWITCH_MODULE_DEFINITION) if your module does not
// need a background thread.
func (helloModule) Runtime() {
	freeswitch.Log.Notice("Ruling the World!\n")
}

// Shutdown is part of freeswitch.Module, though FreeSWITCH skips calling it while
// _ModuleLoad returns SWITCH_STATUS_NOUNLOAD (Go shared libraries cannot be unloaded
// via dlclose()). Do not rely on Shutdown() for critical cleanup.
func (helloModule) Shutdown() {
	freeswitch.Log.Notice("Good bye World!\n")
}

// helloHandler handles `hello <message>` from fs_cli or dialplan APIs.
func helloHandler(cmd string, _ *freeswitch.Session, stream freeswitch.Stream) {
	if cmd == "" {
		stream.Writef("+OK Hello from Go!\n")
		return
	}
	stream.Writef("+OK Hello from api handler: %s\n", cmd)
}

// helloLogHandler exercises all FreeSWITCH log severity levels exposed by freeswitch.Log.
func helloLogHandler(cmd string, _ *freeswitch.Session, stream freeswitch.Stream) {
	if cmd == "" {
		cmd = "hello log test"
	}
	freeswitch.Log.Debug("debug: %s\n", cmd)
	freeswitch.Log.Info("info: %s\n", cmd)
	freeswitch.Log.Notice("notice: %s\n", cmd)
	freeswitch.Log.Warning("warning: %s\n", cmd)
	freeswitch.Log.Error("error: %s\n", cmd)
	// freeswitch.Stream satisfies io.Writer, so standard helpers like fmt.Fprintf work directly.
	fmt.Fprintf(stream, "+OK logged %q at all levels\n", cmd)
}

// helloSessionHandler inspects either the borrowed session (when invoked without
// arguments on an active channel) or a session located by UUID (releasing its read
// lock via defer sess.Unlock()).
func helloSessionHandler(cmd string, session *freeswitch.Session, stream freeswitch.Stream) {
	var sess *freeswitch.Session
	if cmd == "" {
		if !session.IsValid() {
			stream.Writef("-ERR usage: hello_session <uuid>\n")
			return
		}
		sess = session
	} else {
		var ok bool
		sess, ok = freeswitch.LocateSession(cmd)
		if !ok {
			stream.Writef("-ERR session not found: %s\n", cmd)
			return
		}
		defer sess.Unlock()
	}

	caller, ok := sess.GetVariable("caller_id_number")
	if !ok {
		caller = "unknown"
	}
	stream.Writef("+OK session located: %s (caller_id_number=%s)\n", sess.UUID(), caller)
}
