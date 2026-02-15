package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	fsmpb "github.com/brk0v/gofsm/proto/fsm/v1"
)

func TestValidateMachineRejectsUnknownTransitionTarget(t *testing.T) {
	m := &fsmpb.Machine{
		InitialState: "open",
		States: []*fsmpb.State{
			{Name: "open", Next: []string{"missing"}},
		},
	}

	err := validateMachine(m)
	if err == nil || !strings.Contains(err.Error(), "unknown state") {
		t.Fatalf("expected unknown state validation error, got %v", err)
	}
}

func TestWriteMermaidToUsesUniqueGeneratedIDs(t *testing.T) {
	m := &fsmpb.Machine{
		InitialState: "a-b",
		States: []*fsmpb.State{
			{Name: "a-b", Next: []string{"a_b"}},
			{Name: "a_b"},
		},
	}
	states := orderedStates(m)

	var out bytes.Buffer
	if err := writeMermaidTo(&out, m.GetInitialState(), m, states); err != nil {
		t.Fatalf("writeMermaidTo: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, "state \"a-b\" as s0") {
		t.Fatalf("expected first state alias s0, got:\n%s", got)
	}
	if !strings.Contains(got, "state \"a_b\" as s1") {
		t.Fatalf("expected second state alias s1, got:\n%s", got)
	}
	if !strings.Contains(got, "s0 --> s1") {
		t.Fatalf("expected edge from s0 to s1, got:\n%s", got)
	}
}

func TestWriteMermaidToReturnsWriteError(t *testing.T) {
	m := &fsmpb.Machine{
		InitialState: "open",
		States: []*fsmpb.State{
			{Name: "open"},
		},
	}
	states := orderedStates(m)

	w := &failingWriter{failAt: 2}
	err := writeMermaidTo(w, m.GetInitialState(), m, states)
	if !errors.Is(err, errInjectedWrite) {
		t.Fatalf("expected injected write error, got %v", err)
	}
}

var errInjectedWrite = errors.New("injected write failure")

type failingWriter struct {
	writes int
	failAt int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes >= w.failAt {
		return 0, errInjectedWrite
	}
	return len(p), nil
}
