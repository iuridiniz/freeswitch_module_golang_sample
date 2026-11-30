//go:build !cgo

package main

import (
	"bytes"
	"fmt"
	"testing"

	"example.com/freeswitch_mod_hello_world/freeswitch"
)

type testStream struct {
	bytes.Buffer
}

func (s *testStream) Writef(format string, a ...any) {
	fmt.Fprintf(&s.Buffer, format, a...)
}

func TestHelloModuleLifecycle(t *testing.T) {
	var m helloModule
	if err := m.Load(); err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}
	m.Runtime()
	m.Shutdown()
}

func TestHelloHandler(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		want string
	}{
		{
			name: "empty",
			cmd:  "",
			want: "+OK Hello from Go!\n",
		},
		{
			name: "with args",
			cmd:  "golang",
			want: "+OK Hello from api handler: golang\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stream testStream
			helloHandler(tc.cmd, nil, &stream)
			if got := stream.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHelloLogHandler(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		want string
	}{
		{
			name: "empty defaults to hello log test",
			cmd:  "",
			want: "+OK logged \"hello log test\" at all levels\n",
		},
		{
			name: "with message",
			cmd:  "testing levels",
			want: "+OK logged \"testing levels\" at all levels\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stream testStream
			helloLogHandler(tc.cmd, nil, &stream)
			if got := stream.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHelloSessionHandler(t *testing.T) {
	tests := []struct {
		name    string
		cmd     string
		session *freeswitch.Session
		want    string
	}{
		{
			name:    "empty args with nil session",
			cmd:     "",
			session: nil,
			want:    "-ERR usage: hello_session <uuid>\n",
		},
		{
			name:    "unknown uuid",
			cmd:     "00000000-0000-0000-0000-000000000000",
			session: nil,
			want:    "-ERR session not found: 00000000-0000-0000-0000-000000000000\n",
		},
		{
			name: "borrowed session with caller_id_number",
			cmd:  "",
			session: freeswitch.NewTestSession("uuid-1234", map[string]string{
				"caller_id_number": "1001",
			}),
			want: "+OK session located: uuid-1234 (caller_id_number=1001)\n",
		},
		{
			name:    "borrowed session without caller_id_number",
			cmd:     "",
			session: freeswitch.NewTestSession("uuid-5678", nil),
			want:    "+OK session located: uuid-5678 (caller_id_number=unknown)\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stream testStream
			helloSessionHandler(tc.cmd, tc.session, &stream)
			if got := stream.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
