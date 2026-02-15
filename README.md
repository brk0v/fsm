# gofsm

Go finite state machine generator with compile-time-verifiable transitions.

## Model

- Generated code enforces transition types **at compile time** using per-state types and union interfaces **emulaging sumtypes** (unions).
- States and transitions are declared in `protobuf` text format.
- Transitions are not part of `protobuf` and are provided in `CreateFSM`/`CreateFSMWithState`.

## Features

 - **No runtime surptises** – strong typing and compilation time chechks.
 - **Easy to change FSM** – add a new state, regenerate FSM and fix compilation errors.

# Example

Schema: `proto/fsm.proto`

Example FSM config: `examples/simple/fsm.textproto`

```text
initial_state: "open"
states: { name: "open"  next: "read"  next: "write" }
states: { name: "read"  next: "close" }
states: { name: "write" next: "close" }
states: { name: "close" }
```

[FSM](./examples/simple/graph.png)

## Generate

```bash
go run ./cmd/gofsm-gen-fsm -in examples/simple/fsm.textproto -out examples/simple/fsm_gen.go -pkg simple
```

Or from the example package:

```bash
cd examples/simple
go generate ./...
```

## Rust-like behavior

The generator emits:

- One type per state (`Open`, `Read`, `Write`, `Close`)
- Typed union interfaces named by destination set (`ReadWrite`, `ReadWriteClose`, etc.), so adding a new transition changes transition return types at compile time
- Typed transition helpers on state types (`Open{}.ToRead()`, `Open{}.ToWrite()`, `Read{}.ToClose()`)
- `Step`/`Run` dispatch with `switch` on concrete state type (similar to `match` over enum variants)

This makes illegal transitions unrepresentable in user transition signatures.

Example:

```go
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
```
