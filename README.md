# gofsm

Go finite state machine generator with compile-time-verifiable transitions.

## Model

- States and transitions are declared in protobuf text format.
- Transitions are not part of protobuf and are provided in `CreateFSM`/`CreateFSMWithState`.
- Non-terminal states use `On<State>(...) (Next, error)`; terminal states use `On<State>(...) error`.
- `Before<State>` transition hooks are optional and default to no-op (`err=nil`).
- Generated code enforces transition types at compile time using per-state types and union interfaces.

## Spec

Schema: `proto/fsm.proto`

Example spec: `examples/docfsm/machine.textproto`

```text
initial_state: "open"
states: { name: "open"  next: "read"  next: "write" }
states: { name: "read"  next: "close" }
states: { name: "write" next: "close" }
states: { name: "close" }
```

## Generate

```bash
go run ./cmd/gofsm-gen-fsm -in examples/docfsm/machine.textproto -out examples/docfsm/fsm_gen.go -pkg docfsm
```

Or from the example package:

```bash
cd examples/docfsm
go generate ./...
```

## Restore flow

- Persist `fsm.CurrentState().Key()`.
- Load it later with `NewState(key)`.
- Resume with `CreateFSMWithState(restoredState, data, transitions)`.

## Rust-like behavior

The generator emits:

- One type per state (`Open`, `Read`, `Write`, `Close`)
- Typed union interfaces named by destination set (`ReadWrite`, `ReadWriteClose`, etc.), so adding a new transition changes transition return types at compile time
- Typed transition helpers on state types (`Open{}.ToRead()`, `Open{}.ToWrite()`, `Read{}.ToClose()`)
- `Step`/`Run` dispatch with `switch` on concrete state type (similar to `match` over enum variants)

This makes illegal transitions unrepresentable in user transition signatures.
Before hooks run before entering the destination state.

Example:

```go
type Data struct{}

transitions := Transitions[Data]{
	OnOpen: func(_ context.Context, _ Data, s Open) (ReadWrite, error) {
		return s.ToRead(), nil
	},
}

next, _ := transitions.OnOpen(context.Background(), Data{}, Open{})
_ = next
```
