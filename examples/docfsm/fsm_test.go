package docfsm

import (
	"context"
	"testing"
)

func TestRunFromInitial(t *testing.T) {
	hooks := Hooks{
		OnOpen: func(context.Context, Open) (OpenNext, error) {
			return Read{}, nil
		},
		OnRead: func(context.Context, Read) (Close, error) {
			return Close{}, nil
		},
		OnWrite: func(context.Context, Write) (Close, error) {
			return Close{}, nil
		},
	}

	fsm, err := CreateFSM(hooks)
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

func TestRestoreFromStorageState(t *testing.T) {
	hooks := Hooks{
		OnOpen: func(context.Context, Open) (OpenNext, error) {
			return Write{}, nil
		},
		OnRead: func(context.Context, Read) (Close, error) {
			return Close{}, nil
		},
		OnWrite: func(context.Context, Write) (Close, error) {
			return Close{}, nil
		},
	}

	restored, err := DecodeState("write")
	if err != nil {
		t.Fatalf("DecodeState: %v", err)
	}

	fsm, err := CreateFSMWithState(restored, hooks)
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
