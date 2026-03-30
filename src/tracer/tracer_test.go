package tracer

import (
	"bytes"
	"testing"
)

func TestNew(t *testing.T) {
	var buf bytes.Buffer
	tracer := New(&buf)

	if tracer == nil {
		t.Error("Return from New should not be nil")
	} else {
		tracer.Trace("Hello, trace")
		if buf.String() != "Hello, trace\n" {
			t.Errorf("Trace should not write '%s'.", buf.String())
		}
	}
}

func TestTraceWithMultipleArgs(t *testing.T) {
	var buf bytes.Buffer
	tracer := New(&buf)

	tracer.Trace("User:", "Alice", "joined")
	expected := "User: Alice joined\n"
	if buf.String() != expected {
		t.Errorf("Expected '%s', got '%s'", expected, buf.String())
	}
}
