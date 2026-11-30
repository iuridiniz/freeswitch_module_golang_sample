// This file implements a sample FreeSWITCH module in Go.
// It logs lifecycle events (Load, Runtime) and registers three example API commands
// (`hello`, `hello_log`, and `hello_session`) to demonstrate stream output, logging
// severity levels, and session lookup.
//
// All FreeSWITCH↔Go plumbing (cgo, //export entry points, C shims) lives in the
// freeswitch package (see freeswitch/freeswitch.go); this file contains only pure Go
// module logic with no dependency on cgo. To build your own module from this sample,
// replace the handlers here and update the module/API definitions as described in README.md.
package main

import "example.com/freeswitch_mod_hello_world/freeswitch"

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
func (helloModule) Load() {
	freeswitch.Log.Notice("Hello World!\n")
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
func helloHandler(cmd string, _ freeswitch.Session, stream freeswitch.Stream) {
	if cmd == "" {
		stream.Write("+OK Hello from Go!\n")
		return
	}
	stream.Write("+OK Hello from api handler: %s\n", cmd)
}

// helloLogHandler exercises all FreeSWITCH log severity levels exposed by freeswitch.Log.
func helloLogHandler(cmd string, _ freeswitch.Session, stream freeswitch.Stream) {
	if cmd == "" {
		cmd = "hello log test"
	}
	freeswitch.Log.Debug("debug: %s\n", cmd)
	freeswitch.Log.Info("info: %s\n", cmd)
	freeswitch.Log.Notice("notice: %s\n", cmd)
	freeswitch.Log.Warning("warning: %s\n", cmd)
	freeswitch.Log.Error("error: %s\n", cmd)
	stream.Write("+OK logged %q at all levels\n", cmd)
}

// helloSessionHandler demonstrates locating a FreeSWITCH session by UUID and safely
// releasing its read lock with defer sess.Unlock().
func helloSessionHandler(cmd string, _ freeswitch.Session, stream freeswitch.Stream) {
	if cmd == "" {
		stream.Write("-ERR usage: hello_session <uuid>\n")
		return
	}
	sess, ok := freeswitch.LocateSession(cmd)
	if !ok {
		stream.Write("-ERR session not found: %s\n", cmd)
		return
	}
	defer sess.Unlock()

	stream.Write("+OK session located: %s\n", cmd)
}
