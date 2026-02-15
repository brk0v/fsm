package simple

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestRunFromInitial(t *testing.T) {
	type Data struct{}
	transitions := Transitions[Data]{
		OnOpen: func(_ context.Context, _ Data, s Open) (ReadWrite, error) {
			return s.ToRead(), nil
		},
		OnRead: func(context.Context, Data, Read) (Close, error) {
			return Close{}, nil
		},
		OnWrite: func(context.Context, Data, Write) (Close, error) {
			return Close{}, nil
		},
		OnClose: func(context.Context, Data, Close) error {
			return nil
		},
	}

	fsm, err := CreateFSM(Data{}, transitions)
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := final.(Close); !ok {
		t.Fatalf("expected Close, got %T", final)
	}
}

func TestRestoreFromStorageState23123(t *testing.T) {
	type Data struct {
		count int
	}

	data := &Data{}

	transitions := Transitions[*Data]{
		OnOpen: func(_ context.Context, d *Data, s Open) (ReadWrite, error) {
			d.count += 1
			return s.ToRead(), nil
		},
		OnRead: func(_ context.Context, d *Data, s Read) (Close, error) {
			d.count += 1
			return Close{}, nil
		},
		OnWrite: func(_ context.Context, d *Data, s Write) (Close, error) {
			return Close{}, nil
		},
		OnClose: func(_ context.Context, d *Data, s Close) error {
			d.count += 1

			return nil
		},
	}

	fsm, err := CreateFSM(data, transitions)
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := final.(Close); !ok {
		t.Fatalf("expected Close, got %T", final)
	}

	fmt.Println("data count:", data.count) // prints 3
}

func TestRestoreFromStorageState(t *testing.T) {
	type Data struct{}
	transitions := Transitions[Data]{
		OnOpen: func(_ context.Context, _ Data, s Open) (ReadWrite, error) {
			return s.ToWrite(), nil
		},
		OnRead: func(context.Context, Data, Read) (Close, error) {
			return Close{}, nil
		},
		OnWrite: func(context.Context, Data, Write) (Close, error) {
			return Close{}, nil
		},
		OnClose: func(context.Context, Data, Close) error {
			return nil
		},
	}

	restored, err := NewState("write")
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}

	fsm, err := CreateFSMWithState(restored, Data{}, transitions)
	if err != nil {
		t.Fatalf("CreateFSMWithState: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := final.(Close); !ok {
		t.Fatalf("expected Close, got %T", final)
	}
}

type testData struct {
	Steps int
	Trace string
}

func TestDataModifiedOnEveryHookStep(t *testing.T) {
	data := &testData{}
	transitions := Transitions[*testData]{
		OnOpen: func(_ context.Context, d *testData, s Open) (ReadWrite, error) {
			d.Steps++
			d.Trace += "open>"
			return s.ToRead(), nil
		},
		OnRead: func(_ context.Context, d *testData, _ Read) (Close, error) {
			d.Steps++
			d.Trace += "read>"
			return Close{}, nil
		},
		OnWrite: func(_ context.Context, d *testData, _ Write) (Close, error) {
			d.Steps++
			d.Trace += "write>"
			return Close{}, nil
		},
		OnClose: func(_ context.Context, d *testData, _ Close) error {
			d.Steps++
			d.Trace += "close>"
			return nil
		},
	}

	fsm, err := CreateFSM(data, transitions)
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := final.(Close); !ok {
		t.Fatalf("expected Close, got %T", final)
	}

	if data.Steps != 3 {
		t.Fatalf("expected 3 transition steps, got %d", data.Steps)
	}
	if data.Trace != "open>read>close>" {
		t.Fatalf("expected trace open>read>close>, got %q", data.Trace)
	}
}

func TestStateToMethods(t *testing.T) {
	if got := (Open{}).ToRead(); got.Key() != "read" {
		t.Fatalf("expected Open{}.ToRead() key=read, got %q", got.Key())
	}
	if got := (Open{}).ToWrite(); got.Key() != "write" {
		t.Fatalf("expected Open{}.ToWrite() key=write, got %q", got.Key())
	}
	if got := (Read{}).ToClose(); got.Key() != "close" {
		t.Fatalf("expected Read{}.ToClose() key=close, got %q", got.Key())
	}
	if got := (Write{}).ToClose(); got.Key() != "close" {
		t.Fatalf("expected Write{}.ToClose() key=close, got %q", got.Key())
	}
}

func TestRunExecutesTransitionHandlersInOrder(t *testing.T) {
	type Data struct {
		Trace string
	}
	data := &Data{}
	transitions := Transitions[*Data]{
		OnOpen: func(_ context.Context, d *Data, s Open) (ReadWrite, error) {
			d.Trace += "on-open>"
			return s.ToRead(), nil
		},
		OnRead: func(_ context.Context, d *Data, s Read) (Close, error) {
			d.Trace += "on-read>"
			return Close{}, nil
		},
		OnWrite: func(_ context.Context, d *Data, s Write) (Close, error) {
			return Close{}, nil
		},
		OnClose: func(_ context.Context, d *Data, s Close) error {
			d.Trace += "on-close>"
			return nil
		},
	}

	fsm, err := CreateFSM(data, transitions)
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := final.(Close); !ok {
		t.Fatalf("expected Close, got %T", final)
	}
	if data.Trace != "on-open>on-read>on-close>" {
		t.Fatalf("expected trace on-open>on-read>on-close>, got %q", data.Trace)
	}
}

func TestStepTransitionErrorKeepsCurrentState(t *testing.T) {
	type Data struct {
		Trace string
	}
	data := &Data{}
	boom := errors.New("on-open failed")
	transitions := Transitions[*Data]{
		OnOpen: func(_ context.Context, d *Data, s Open) (ReadWrite, error) {
			d.Trace += "on-open>"
			return s.ToRead(), boom
		},
		OnRead: func(_ context.Context, d *Data, s Read) (Close, error) {
			return Close{}, nil
		},
		OnWrite: func(_ context.Context, d *Data, s Write) (Close, error) {
			return Close{}, nil
		},
		OnClose: func(_ context.Context, d *Data, s Close) error {
			return nil
		},
	}

	fsm, err := CreateFSM(data, transitions)
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	next, done, err := fsm.Step(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("expected transition error, got %v", err)
	}
	if done {
		t.Fatalf("unexpected done=true")
	}
	if _, ok := next.(Open); !ok {
		t.Fatalf("expected state to remain Open, got %T", next)
	}
	if data.Trace != "on-open>" {
		t.Fatalf("expected trace to include only failing transition, got %q", data.Trace)
	}
}

func TestRunTransitionErrorKeepsCurrentState(t *testing.T) {
	type Data struct {
		Trace string
	}
	data := &Data{}
	boom := errors.New("on-open failed")
	transitions := Transitions[*Data]{
		OnOpen: func(_ context.Context, d *Data, s Open) (ReadWrite, error) {
			d.Trace += "on-open>"
			return s.ToRead(), boom
		},
		OnRead: func(_ context.Context, d *Data, s Read) (Close, error) {
			return Close{}, nil
		},
		OnWrite: func(_ context.Context, d *Data, s Write) (Close, error) {
			return Close{}, nil
		},
		OnClose: func(_ context.Context, d *Data, s Close) error {
			return nil
		},
	}

	fsm, err := CreateFSM(data, transitions)
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("expected transition error, got %v", err)
	}
	if _, ok := final.(Open); !ok {
		t.Fatalf("expected final state to remain Open, got %T", final)
	}
	if data.Trace != "on-open>" {
		t.Fatalf("expected trace to include only failing transition, got %q", data.Trace)
	}
}

func TestCreateFSMWithNilStartReturnsError(t *testing.T) {
	type Data struct{}
	transitions := Transitions[Data]{
		OnOpen: func(_ context.Context, _ Data, s Open) (ReadWrite, error) {
			return s.ToRead(), nil
		},
		OnRead: func(context.Context, Data, Read) (Close, error) {
			return Close{}, nil
		},
		OnWrite: func(context.Context, Data, Write) (Close, error) {
			return Close{}, nil
		},
		OnClose: func(context.Context, Data, Close) error {
			return nil
		},
	}

	_, err := CreateFSMWithState(nil, Data{}, transitions)
	if err == nil || err.Error() != "start state is nil" {
		t.Fatalf("expected start state is nil error, got %v", err)
	}
}
