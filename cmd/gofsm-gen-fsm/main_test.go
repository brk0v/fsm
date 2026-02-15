package main

import (
	"strings"
	"testing"

	fsmpb "github.com/brk0v/gofsm/proto/fsm/v1"
)

func TestBuildModelSuccess(t *testing.T) {
	spec := &fsmpb.Machine{
		InitialState: "open",
		States: []*fsmpb.State{
			{Name: "open", Next: []string{"read", "write"}},
			{Name: "read", Next: []string{"close"}},
			{Name: "write", Next: []string{"close"}},
			{Name: "close"},
		},
	}

	model, err := buildModel(spec, "samplepkg", "fsm.textproto")
	if err != nil {
		t.Fatalf("buildModel: %v", err)
	}

	if model.InitialType != "Open" {
		t.Fatalf("expected initial type Open, got %q", model.InitialType)
	}
	if got := strings.Join(model.OrderedKeys, ","); got != "close,open,read,write" {
		t.Fatalf("expected sorted keys close,open,read,write, got %q", got)
	}
	if got := model.UnionByState["open"]; got != "ReadWrite" {
		t.Fatalf("expected union ReadWrite for open, got %q", got)
	}
	if got := model.UnionReturnBy["read"]; got != "Close" {
		t.Fatalf("expected return type Close for read, got %q", got)
	}
	if got := strings.Join(model.StateToUnions["read"], ","); got != "ReadWrite" {
		t.Fatalf("expected read to be in ReadWrite union, got %q", got)
	}
	if model.PackageName != "samplepkg" {
		t.Fatalf("expected package samplepkg, got %q", model.PackageName)
	}
	if model.SourceFilename != "fsm.textproto" {
		t.Fatalf("expected source fsm.textproto, got %q", model.SourceFilename)
	}
}

func TestBuildModelValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		spec    *fsmpb.Machine
		wantErr string
	}{
		{
			name: "missing initial_state",
			spec: &fsmpb.Machine{
				States: []*fsmpb.State{{Name: "open"}},
			},
			wantErr: "machine.initial_state is required",
		},
		{
			name: "duplicate state name",
			spec: &fsmpb.Machine{
				InitialState: "open",
				States: []*fsmpb.State{
					{Name: "open"},
					{Name: "open"},
				},
			},
			wantErr: `duplicate state.name: "open"`,
		},
		{
			name: "duplicate transition target",
			spec: &fsmpb.Machine{
				InitialState: "open",
				States: []*fsmpb.State{
					{Name: "open", Next: []string{"close", "close"}},
					{Name: "close"},
				},
			},
			wantErr: `state "open" has duplicate transition to "close"`,
		},
		{
			name: "unknown transition target",
			spec: &fsmpb.Machine{
				InitialState: "open",
				States: []*fsmpb.State{
					{Name: "open", Next: []string{"missing"}},
				},
			},
			wantErr: `state "open" has transition to unknown state "missing"`,
		},
		{
			name: "initial_state not declared",
			spec: &fsmpb.Machine{
				InitialState: "missing",
				States: []*fsmpb.State{
					{Name: "open"},
				},
			},
			wantErr: `initial_state "missing" is not declared in states`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildModel(tt.spec, "pkg", "source.textproto")
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("expected error containing %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

func TestToExportedIdent(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "open-file", want: "OpenFile"},
		{in: "OPEN_file", want: "OpenFile"},
		{in: "123-start", want: "S123Start"},
		{in: "---", want: "X"},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := toExportedIdent(tt.in); got != tt.want {
				t.Fatalf("toExportedIdent(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
