package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	specpb "github.com/brk0v/gosm/proto"
	"google.golang.org/protobuf/encoding/prototext"
)

type stateInfo struct {
	Key      string
	TypeName string
	NextKeys []string
}

type machineModel struct {
	NameType       string
	InitialKey     string
	InitialType    string
	States         []stateInfo
	StatesByKey    map[string]stateInfo
	UnionByState   map[string]string
	StateToUnions  map[string][]string
	NonTerminal    []stateInfo
	UnionReturnBy  map[string]string
	OrderedKeys    []string
	PackageName    string
	SourceFilename string
}

func main() {
	in := flag.String("in", "", "input prototext machine spec")
	out := flag.String("out", "", "output Go file")
	pkg := flag.String("pkg", "fsm", "output package name")
	flag.Parse()

	if *in == "" || *out == "" {
		die("-in and -out are required")
	}

	spec, err := readSpec(*in)
	if err != nil {
		die(err.Error())
	}

	model, err := buildModel(spec, *pkg, filepath.Base(*in))
	if err != nil {
		die(err.Error())
	}

	code, err := generate(model)
	if err != nil {
		die(err.Error())
	}

	if err := os.WriteFile(*out, code, 0o644); err != nil {
		die(fmt.Sprintf("write output: %v", err))
	}
}

func readSpec(path string) (*specpb.Machine, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read spec: %w", err)
	}

	m := &specpb.Machine{}
	if err := prototext.Unmarshal(raw, m); err != nil {
		return nil, fmt.Errorf("parse prototext: %w", err)
	}
	return m, nil
}

func buildModel(spec *specpb.Machine, pkg, sourceName string) (machineModel, error) {
	if spec.GetName() == "" {
		return machineModel{}, errors.New("machine.name is required")
	}
	if spec.GetInitialState() == "" {
		return machineModel{}, errors.New("machine.initial_state is required")
	}
	if len(spec.GetStates()) == 0 {
		return machineModel{}, errors.New("machine.states must not be empty")
	}

	statesByKey := make(map[string]stateInfo, len(spec.GetStates()))
	typeNameByKey := make(map[string]string, len(spec.GetStates()))
	typeNames := make(map[string]string, len(spec.GetStates()))

	for _, s := range spec.GetStates() {
		k := strings.TrimSpace(s.GetName())
		if k == "" {
			return machineModel{}, errors.New("state.name is required")
		}
		if _, exists := statesByKey[k]; exists {
			return machineModel{}, fmt.Errorf("duplicate state.name: %q", k)
		}

		tn := toExportedIdent(k)
		if prev, exists := typeNames[tn]; exists {
			return machineModel{}, fmt.Errorf("state names %q and %q collide to type %q; rename one state", prev, k, tn)
		}
		typeNames[tn] = k
		typeNameByKey[k] = tn

		nextSeen := map[string]struct{}{}
		next := make([]string, 0, len(s.GetNext()))
		for _, n := range s.GetNext() {
			nk := strings.TrimSpace(n)
			if nk == "" {
				return machineModel{}, fmt.Errorf("state %q has empty transition target", k)
			}
			if _, exists := nextSeen[nk]; exists {
				return machineModel{}, fmt.Errorf("state %q has duplicate transition to %q", k, nk)
			}
			nextSeen[nk] = struct{}{}
			next = append(next, nk)
		}

		statesByKey[k] = stateInfo{Key: k, TypeName: tn, NextKeys: next}
	}

	for _, st := range statesByKey {
		for _, nk := range st.NextKeys {
			if _, exists := statesByKey[nk]; !exists {
				return machineModel{}, fmt.Errorf("state %q has transition to unknown state %q", st.Key, nk)
			}
		}
	}

	initial, ok := statesByKey[spec.GetInitialState()]
	if !ok {
		return machineModel{}, fmt.Errorf("initial_state %q is not declared in states", spec.GetInitialState())
	}

	orderedKeys := make([]string, 0, len(statesByKey))
	for k := range statesByKey {
		orderedKeys = append(orderedKeys, k)
	}
	sort.Strings(orderedKeys)

	states := make([]stateInfo, 0, len(orderedKeys))
	nonTerminal := make([]stateInfo, 0, len(orderedKeys))
	for _, k := range orderedKeys {
		st := statesByKey[k]
		states = append(states, st)
		if len(st.NextKeys) > 0 {
			nonTerminal = append(nonTerminal, st)
		}
	}

	unionByState := map[string]string{}
	stateToUnions := map[string][]string{}
	unionReturnBy := map[string]string{}
	for _, st := range nonTerminal {
		if len(st.NextKeys) > 1 {
			u := st.TypeName + "Next"
			unionByState[st.Key] = u
			unionReturnBy[st.Key] = u
			for _, nk := range st.NextKeys {
				stateToUnions[nk] = append(stateToUnions[nk], u)
			}
			continue
		}
		nk := st.NextKeys[0]
		unionReturnBy[st.Key] = statesByKey[nk].TypeName
	}

	for k := range stateToUnions {
		sort.Strings(stateToUnions[k])
	}

	return machineModel{
		NameType:       toExportedIdent(spec.GetName()),
		InitialKey:     initial.Key,
		InitialType:    initial.TypeName,
		States:         states,
		StatesByKey:    statesByKey,
		UnionByState:   unionByState,
		StateToUnions:  stateToUnions,
		NonTerminal:    nonTerminal,
		UnionReturnBy:  unionReturnBy,
		OrderedKeys:    orderedKeys,
		PackageName:    pkg,
		SourceFilename: sourceName,
	}, nil
}

func generate(m machineModel) ([]byte, error) {
	var b bytes.Buffer

	b.WriteString("// Code generated by gosm-gen from ")
	b.WriteString(m.SourceFilename)
	b.WriteString(". DO NOT EDIT.\n")
	b.WriteString("\n")
	b.WriteString("package ")
	b.WriteString(m.PackageName)
	b.WriteString("\n\n")
	b.WriteString("import (\n")
	b.WriteString("\t\"context\"\n")
	b.WriteString("\t\"fmt\"\n")
	b.WriteString(")\n\n")

	b.WriteString("type State interface {\n")
	b.WriteString("\tisState()\n")
	b.WriteString("\tKey() string\n")
	b.WriteString("}\n\n")

	b.WriteString("type RestorableState interface {\n")
	b.WriteString("\tState\n")
	b.WriteString("\tisRestorableState()\n")
	b.WriteString("}\n\n")

	for _, st := range m.States {
		b.WriteString("type ")
		b.WriteString(st.TypeName)
		b.WriteString(" struct{}\n\n")
		b.WriteString("func (")
		b.WriteString(st.TypeName)
		b.WriteString(") isState() {}\n")
		b.WriteString("func (")
		b.WriteString(st.TypeName)
		b.WriteString(") isRestorableState() {}\n")
		b.WriteString("func (")
		b.WriteString(st.TypeName)
		b.WriteString(") Key() string { return ")
		b.WriteString(quote(st.Key))
		b.WriteString(" }\n")
		for _, u := range m.StateToUnions[st.Key] {
			b.WriteString("func (")
			b.WriteString(st.TypeName)
			b.WriteString(") ")
			b.WriteString("is")
			b.WriteString(u)
			b.WriteString("() {}\n")
		}
		b.WriteString("\n")
	}

	for _, st := range m.NonTerminal {
		if len(st.NextKeys) <= 1 {
			continue
		}
		u := m.UnionByState[st.Key]
		b.WriteString("type ")
		b.WriteString(u)
		b.WriteString(" interface {\n")
		b.WriteString("\tRestorableState\n")
		b.WriteString("\tis")
		b.WriteString(u)
		b.WriteString("()\n")
		b.WriteString("}\n\n")
	}

	b.WriteString("type Hooks struct {\n")
	for _, st := range m.NonTerminal {
		b.WriteString("\tOn")
		b.WriteString(st.TypeName)
		b.WriteString(" func(context.Context, ")
		b.WriteString(st.TypeName)
		b.WriteString(") (")
		b.WriteString(m.UnionReturnBy[st.Key])
		b.WriteString(", error)\n")
	}
	b.WriteString("}\n\n")

	b.WriteString("func (h Hooks) Validate() error {\n")
	for _, st := range m.NonTerminal {
		b.WriteString("\tif h.On")
		b.WriteString(st.TypeName)
		b.WriteString(" == nil {\n")
		b.WriteString("\t\treturn fmt.Errorf(\"missing hook On")
		b.WriteString(st.TypeName)
		b.WriteString("\")\n")
		b.WriteString("\t}\n")
	}
	b.WriteString("\treturn nil\n")
	b.WriteString("}\n\n")

	b.WriteString("type FSM struct {\n")
	b.WriteString("\tstate RestorableState\n")
	b.WriteString("\thooks Hooks\n")
	b.WriteString("}\n\n")

	b.WriteString("func CreateFSM(hooks Hooks) (*FSM, error) {\n")
	b.WriteString("\treturn CreateFSMWithState(")
	b.WriteString(m.InitialType)
	b.WriteString("{}, hooks)\n")
	b.WriteString("}\n\n")

	b.WriteString("func CreateFSMWithState(start RestorableState, hooks Hooks) (*FSM, error) {\n")
	b.WriteString("\tif err := hooks.Validate(); err != nil {\n")
	b.WriteString("\t\treturn nil, err\n")
	b.WriteString("\t}\n")
	b.WriteString("\tif !isKnownState(start) {\n")
	b.WriteString("\t\treturn nil, fmt.Errorf(\"unknown start state key %q\", start.Key())\n")
	b.WriteString("\t}\n")
	b.WriteString("\treturn &FSM{state: start, hooks: hooks}, nil\n")
	b.WriteString("}\n\n")

	b.WriteString("func (f *FSM) CurrentState() RestorableState {\n")
	b.WriteString("\treturn f.state\n")
	b.WriteString("}\n\n")

	b.WriteString("func (f *FSM) Run(ctx context.Context) (RestorableState, error) {\n")
	b.WriteString("\tfor {\n")
	b.WriteString("\t\tnext, done, err := f.Step(ctx)\n")
	b.WriteString("\t\tif err != nil {\n")
	b.WriteString("\t\t\treturn f.state, err\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t\tif done {\n")
	b.WriteString("\t\t\treturn next, nil\n")
	b.WriteString("\t\t}\n")
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")

	b.WriteString("func (f *FSM) Step(ctx context.Context) (RestorableState, bool, error) {\n")
	b.WriteString("\tselect {\n")
	b.WriteString("\tcase <-ctx.Done():\n")
	b.WriteString("\t\treturn f.state, false, ctx.Err()\n")
	b.WriteString("\tdefault:\n")
	b.WriteString("\t}\n\n")
	b.WriteString("\tswitch s := f.state.(type) {\n")
	for _, st := range m.States {
		b.WriteString("\tcase ")
		b.WriteString(st.TypeName)
		b.WriteString(":\n")
		if len(st.NextKeys) == 0 {
			b.WriteString("\t\treturn s, true, nil\n")
			continue
		}
		b.WriteString("\t\tnext, err := f.hooks.On")
		b.WriteString(st.TypeName)
		b.WriteString("(ctx, s)\n")
		b.WriteString("\t\tif err != nil {\n")
		b.WriteString("\t\t\treturn s, false, err\n")
		b.WriteString("\t\t}\n")
		b.WriteString("\t\tf.state = next\n")
		b.WriteString("\t\treturn next, false, nil\n")
	}
	b.WriteString("\tdefault:\n")
	b.WriteString("\t\treturn f.state, false, fmt.Errorf(\"unhandled state type %T\", f.state)\n")
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")

	b.WriteString("func DecodeState(key string) (RestorableState, error) {\n")
	b.WriteString("\tswitch key {\n")
	for _, st := range m.States {
		b.WriteString("\tcase ")
		b.WriteString(quote(st.Key))
		b.WriteString(":\n")
		b.WriteString("\t\treturn ")
		b.WriteString(st.TypeName)
		b.WriteString("{}, nil\n")
	}
	b.WriteString("\tdefault:\n")
	b.WriteString("\t\treturn nil, fmt.Errorf(\"unknown state key %q\", key)\n")
	b.WriteString("\t}\n")
	b.WriteString("}\n\n")

	b.WriteString("func isKnownState(s RestorableState) bool {\n")
	b.WriteString("\tswitch s.(type) {\n")
	for _, st := range m.States {
		b.WriteString("\tcase ")
		b.WriteString(st.TypeName)
		b.WriteString(":\n")
		b.WriteString("\t\treturn true\n")
	}
	b.WriteString("\tdefault:\n")
	b.WriteString("\t\treturn false\n")
	b.WriteString("\t}\n")
	b.WriteString("}\n")

	formatted, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated source: %w", err)
	}
	return formatted, nil
}

func toExportedIdent(raw string) string {
	parts := splitIdent(raw)
	if len(parts) == 0 {
		return "X"
	}
	for i := range parts {
		r := []rune(parts[i])
		if len(r) == 0 {
			continue
		}
		r[0] = unicode.ToUpper(r[0])
		for j := 1; j < len(r); j++ {
			r[j] = unicode.ToLower(r[j])
		}
		parts[i] = string(r)
	}
	joined := strings.Join(parts, "")
	if len(joined) == 0 {
		return "X"
	}
	first := rune(joined[0])
	if unicode.IsDigit(first) {
		return "S" + joined
	}
	return joined
}

func splitIdent(s string) []string {
	var parts []string
	var cur []rune
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur = append(cur, r)
			continue
		}
		if len(cur) > 0 {
			parts = append(parts, string(cur))
			cur = cur[:0]
		}
	}
	if len(cur) > 0 {
		parts = append(parts, string(cur))
	}
	return parts
}

func quote(s string) string {
	return fmt.Sprintf("%q", s)
}

func die(msg string) {
	fmt.Fprintln(os.Stderr, "gosm-gen:", msg)
	os.Exit(1)
}
