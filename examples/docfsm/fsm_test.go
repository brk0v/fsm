package docfsm

import (
	"context"
	"testing"
)

func TestRunFromInitial(t *testing.T) {
	hooks := Hooks{
		OnOpen: func(_ context.Context, s Open) (ReadWrite, error) {
			return s.ToRead(), nil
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
		OnOpen: func(_ context.Context, s Open) (ReadWrite, error) {
			return s.ToWrite(), nil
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
