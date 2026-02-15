package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	fsmpb "github.com/brk0v/gofsm/proto/fsm/v1"
	"google.golang.org/protobuf/encoding/prototext"
)

func main() {
	inPath := flag.String("in", "examples/complex/fsm.textproto", "path to FSM textproto")
	outBase := flag.String("out", "", "output file base path without extension (default: input path without extension)")
	layout := flag.String("layout", "dot", "graphviz layout engine (dot, neato, fdp, sfdp, twopi, circo)")
	flag.Parse()

	machine, err := loadMachine(*inPath)
	if err != nil {
		exitErr("load machine", err)
	}
	if err := validateMachine(machine); err != nil {
		exitErr("validate machine", err)
	}

	states := orderedStates(machine)
	base := *outBase
	if base == "" {
		base = strings.TrimSuffix(*inPath, filepath.Ext(*inPath))
	}

	dotSrc, err := buildDOT(machine, states)
	if err != nil {
		exitErr("build dot", err)
	}

	svgPath := base + ".svg"
	pngPath := base + ".png"
	mermaidPath := base + ".mmd"

	if err := runGraphviz(*layout, dotSrc, "svg", svgPath); err != nil {
		exitErr("write svg", err)
	}
	if err := runGraphviz(*layout, dotSrc, "png", pngPath); err != nil {
		exitErr("write png", err)
	}
	if err := writeMermaid(mermaidPath, machine.GetInitialState(), machine, states); err != nil {
		exitErr("write mermaid", err)
	}

	fmt.Printf("generated %s, %s and %s\n", svgPath, pngPath, mermaidPath)
}

func exitErr(action string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", action, err)
	os.Exit(1)
}

func loadMachine(path string) (*fsmpb.Machine, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m fsmpb.Machine
	if err := prototext.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func orderedStates(m *fsmpb.Machine) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(m.GetStates())+1)

	if s := m.GetInitialState(); s != "" {
		seen[s] = true
		out = append(out, s)
	}

	for _, st := range m.GetStates() {
		name := st.GetName()
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}

	for _, st := range m.GetStates() {
		for _, nx := range st.GetNext() {
			if nx == "" || seen[nx] {
				continue
			}
			seen[nx] = true
			out = append(out, nx)
		}
	}

	return out
}

func validateMachine(m *fsmpb.Machine) error {
	if len(m.GetStates()) == 0 {
		return errors.New("machine has no states")
	}
	if m.GetInitialState() == "" {
		return errors.New("machine.initial_state is required")
	}

	declared := make(map[string]struct{}, len(m.GetStates()))
	for _, st := range m.GetStates() {
		name := strings.TrimSpace(st.GetName())
		if name == "" {
			return errors.New("state.name is required")
		}
		if _, exists := declared[name]; exists {
			return fmt.Errorf("duplicate state.name %q", name)
		}
		declared[name] = struct{}{}
	}

	if _, exists := declared[m.GetInitialState()]; !exists {
		return fmt.Errorf("initial_state %q is not declared in states", m.GetInitialState())
	}

	for _, st := range m.GetStates() {
		for _, nx := range st.GetNext() {
			next := strings.TrimSpace(nx)
			if next == "" {
				return fmt.Errorf("state %q has empty transition target", st.GetName())
			}
			if _, exists := declared[next]; !exists {
				return fmt.Errorf("state %q has transition to unknown state %q", st.GetName(), next)
			}
		}
	}
	return nil
}

func buildStateIDs(states []string) map[string]string {
	ids := make(map[string]string, len(states))
	for i, state := range states {
		ids[state] = fmt.Sprintf("s%d", i)
	}
	return ids
}

func buildDOT(m *fsmpb.Machine, states []string) (string, error) {
	stateIDs := buildStateIDs(states)

	var b strings.Builder
	b.WriteString("digraph fsm {\n")
	b.WriteString("  rankdir=LR;\n")
	b.WriteString("  labelloc=t;\n")
	b.WriteString("  label=\"FSM\";\n")
	b.WriteString("  fontname=\"Helvetica\";\n")
	b.WriteString("  node [shape=circle, fontname=\"Helvetica\", color=\"#1f2937\"];\n")
	b.WriteString("  edge [fontname=\"Helvetica\", color=\"#4a4a4a\"];\n")

	for _, s := range states {
		id := stateIDs[s]
		attrs := []string{fmt.Sprintf("label=%q", s)}
		if s == m.GetInitialState() {
			attrs = append(attrs, "shape=doublecircle", "style=filled", "fillcolor=\"#ecfdf5\"", "color=\"#166534\"")
		}
		b.WriteString(fmt.Sprintf("  %s [%s];\n", id, strings.Join(attrs, ", ")))
	}

	for _, st := range m.GetStates() {
		from := st.GetName()
		if from == "" {
			continue
		}
		fromID := stateIDs[from]
		if fromID == "" {
			return "", fmt.Errorf("state %q missing id", from)
		}
		for _, nx := range st.GetNext() {
			if nx == "" {
				continue
			}
			toID := stateIDs[nx]
			if toID == "" {
				return "", fmt.Errorf("transition target %q missing id", nx)
			}
			b.WriteString(fmt.Sprintf("  %s -> %s;\n", fromID, toID))
		}
	}

	if initial := m.GetInitialState(); initial != "" {
		initialID := stateIDs[initial]
		if initialID != "" {
			b.WriteString("  __start [shape=point, label=\"\"];\n")
			b.WriteString(fmt.Sprintf("  __start -> %s;\n", initialID))
		}
	}

	b.WriteString("}\n")
	return b.String(), nil
}

func runGraphviz(layout, dotSource, format, outPath string) error {
	cmd := exec.Command(layout, "-T"+format, "-o", outPath)
	cmd.Stdin = strings.NewReader(dotSource)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("graphviz binary %q not found in PATH", layout)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return err
		}
		return fmt.Errorf("graphviz failed: %s", msg)
	}
	return nil
}

func writeMermaid(path, initial string, m *fsmpb.Machine, states []string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}

	if err := writeMermaidTo(f, initial, m, states); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func writeMermaidTo(w io.Writer, initial string, m *fsmpb.Machine, states []string) error {
	if _, err := fmt.Fprintln(w, "stateDiagram-v2"); err != nil {
		return err
	}

	ids := buildStateIDs(states)
	for _, s := range states {
		if _, err := fmt.Fprintf(w, "    state %q as %s\n", s, ids[s]); err != nil {
			return err
		}
	}

	if initial != "" && ids[initial] != "" {
		if _, err := fmt.Fprintf(w, "    [*] --> %s\n", ids[initial]); err != nil {
			return err
		}
	}

	for _, st := range m.GetStates() {
		from := st.GetName()
		if from == "" {
			continue
		}
		fromID := ids[from]
		if fromID == "" {
			continue
		}
		for _, nx := range st.GetNext() {
			if nx == "" {
				continue
			}
			toID := ids[nx]
			if toID == "" {
				continue
			}
			if _, err := fmt.Fprintf(w, "    %s --> %s\n", fromID, toID); err != nil {
				return err
			}
		}
	}
	return nil
}
