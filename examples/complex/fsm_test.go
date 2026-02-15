package complex

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type testData struct {
	Trace []string
}

func baseTransitions() Transitions[*testData] {
	return Transitions[*testData]{
		OnReportIssue: func(_ context.Context, d *testData, s ReportIssue) (Triage, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToTriage(), nil
		},
		OnTriage: func(_ context.Context, d *testData, s Triage) (OnSiteDispatchRemoteDiagnosis, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToRemoteDiagnosis(), nil
		},
		OnRemoteDiagnosis: func(_ context.Context, d *testData, s RemoteDiagnosis) (ClosedUnrepairablePartsOrderingScheduleRepair, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToPartsOrdering(), nil
		},
		OnOnSiteDispatch: func(_ context.Context, d *testData, s OnSiteDispatch) (PartsOrderingScheduleRepair, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToScheduleRepair(), nil
		},
		OnPartsOrdering: func(_ context.Context, d *testData, s PartsOrdering) (WaitForParts, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToWaitForParts(), nil
		},
		OnWaitForParts: func(_ context.Context, d *testData, s WaitForParts) (PartsOrderingScheduleRepair, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToScheduleRepair(), nil
		},
		OnScheduleRepair: func(_ context.Context, d *testData, s ScheduleRepair) (PerformRepair, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToPerformRepair(), nil
		},
		OnPerformRepair: func(_ context.Context, d *testData, s PerformRepair) (QualityCheck, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToQualityCheck(), nil
		},
		OnQualityCheck: func(_ context.Context, d *testData, s QualityCheck) (CustomerConfirmationPerformRepair, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToCustomerConfirmation(), nil
		},
		OnCustomerConfirmation: func(_ context.Context, d *testData, s CustomerConfirmation) (ClosedResolvedClosedUnrepairable, error) {
			d.Trace = append(d.Trace, s.Key())
			return s.ToClosedResolved(), nil
		},
		OnClosedResolved: func(_ context.Context, d *testData, s ClosedResolved) error {
			d.Trace = append(d.Trace, s.Key())
			return nil
		},
		OnClosedUnrepairable: func(_ context.Context, d *testData, s ClosedUnrepairable) error {
			d.Trace = append(d.Trace, s.Key())
			return nil
		},
	}
}

func TestRunDriverToResolvedFinal(t *testing.T) {
	data := &testData{}
	fsm, err := CreateFSM(data, baseTransitions())
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := final.(ClosedResolved); !ok {
		t.Fatalf("expected ClosedResolved final, got %T", final)
	}

	trace := strings.Join(data.Trace, ">")
	want := "report_issue>triage>remote_diagnosis>parts_ordering>wait_for_parts>schedule_repair>perform_repair>quality_check>customer_confirmation>closed_resolved"
	if trace != want {
		t.Fatalf("trace mismatch\nwant: %s\n got: %s", want, trace)
	}
}

func TestRunFromRestoredStateToOtherFinal(t *testing.T) {
	data := &testData{}
	tr := baseTransitions()
	tr.OnOnSiteDispatch = func(_ context.Context, d *testData, s OnSiteDispatch) (PartsOrderingScheduleRepair, error) {
		d.Trace = append(d.Trace, s.Key())
		return s.ToPartsOrdering(), nil
	}
	tr.OnWaitForParts = func(_ context.Context, d *testData, s WaitForParts) (PartsOrderingScheduleRepair, error) {
		d.Trace = append(d.Trace, s.Key())
		return s.ToScheduleRepair(), nil
	}
	tr.OnCustomerConfirmation = func(_ context.Context, d *testData, s CustomerConfirmation) (ClosedResolvedClosedUnrepairable, error) {
		d.Trace = append(d.Trace, s.Key())
		return s.ToClosedUnrepairable(), nil
	}

	restored, err := NewState("on_site_dispatch")
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	fsm, err := CreateFSMWithState(restored, data, tr)
	if err != nil {
		t.Fatalf("CreateFSMWithState: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := final.(ClosedUnrepairable); !ok {
		t.Fatalf("expected ClosedUnrepairable final, got %T", final)
	}
	if got := data.Trace[len(data.Trace)-1]; got != "closed_unrepairable" {
		t.Fatalf("expected terminal hook to run for closed_unrepairable, got tail %q", got)
	}
}

func TestBeforeHookRunsBeforeStateChange(t *testing.T) {
	data := &testData{}
	tr := baseTransitions()
	tr.BeforeTriage = func(_ context.Context, d *testData) error {
		d.Trace = append(d.Trace, "before-triage")
		return nil
	}

	fsm, err := CreateFSM(data, tr)
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	next, done, err := fsm.Step(context.Background())
	if err != nil {
		t.Fatalf("Step: %v", err)
	}
	if done {
		t.Fatalf("unexpected done=true")
	}
	if _, ok := next.(Triage); !ok {
		t.Fatalf("expected next Triage, got %T", next)
	}
	trace := strings.Join(data.Trace, ">")
	if trace != "report_issue>before-triage" {
		t.Fatalf("unexpected trace order: %s", trace)
	}
}

func TestBeforeHookErrorBlocksTransition(t *testing.T) {
	data := &testData{}
	tr := baseTransitions()
	boom := errors.New("before-failed")
	tr.BeforeTriage = func(context.Context, *testData) error { return boom }

	fsm, err := CreateFSM(data, tr)
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	next, done, err := fsm.Step(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("expected before error, got %v", err)
	}
	if done {
		t.Fatalf("unexpected done=true")
	}
	if _, ok := next.(ReportIssue); !ok {
		t.Fatalf("expected state to stay ReportIssue, got %T", next)
	}
	if _, ok := fsm.CurrentState().(ReportIssue); !ok {
		t.Fatalf("fsm state should remain ReportIssue, got %T", fsm.CurrentState())
	}
}

func TestTransitionErrorAfterBeforeHook(t *testing.T) {
	data := &testData{}
	tr := baseTransitions()
	boom := errors.New("on-failed")
	tr.OnReportIssue = func(_ context.Context, d *testData, s ReportIssue) (Triage, error) {
		d.Trace = append(d.Trace, s.Key())
		return s.ToTriage(), boom
	}
	tr.BeforeTriage = func(_ context.Context, d *testData) error {
		d.Trace = append(d.Trace, "before-triage")
		return nil
	}

	fsm, err := CreateFSM(data, tr)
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
	if _, ok := next.(ReportIssue); !ok {
		t.Fatalf("expected returned state ReportIssue on error, got %T", next)
	}
	if strings.Join(data.Trace, ">") != "report_issue>before-triage" {
		t.Fatalf("unexpected trace: %v", data.Trace)
	}
}

func TestCanceledContextStopsStep(t *testing.T) {
	fsm, err := CreateFSM(&testData{}, baseTransitions())
	if err != nil {
		t.Fatalf("CreateFSM: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	st, done, err := fsm.Step(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled, got %v", err)
	}
	if done {
		t.Fatalf("unexpected done=true")
	}
	if _, ok := st.(ReportIssue); !ok {
		t.Fatalf("expected current state ReportIssue, got %T", st)
	}
}

func TestCreateWithUnknownStartAndUnknownRestoreKey(t *testing.T) {
	if _, err := NewState("not-a-state"); err == nil {
		t.Fatalf("expected error from NewState for unknown key")
	}

	_, err := CreateFSMWithState(unknownStartState{}, &testData{}, baseTransitions())
	if err == nil || !strings.Contains(err.Error(), "unknown start state") {
		t.Fatalf("expected unknown start state error, got %v", err)
	}
}

type bogusNext struct{}

func (bogusNext) isState()                         {}
func (bogusNext) Key() string                      { return "bogus" }
func (bogusNext) isOnSiteDispatchRemoteDiagnosis() {}

func TestUnhandledTransitionTargetType(t *testing.T) {
	data := &testData{}
	tr := baseTransitions()
	tr.OnTriage = func(_ context.Context, d *testData, s Triage) (OnSiteDispatchRemoteDiagnosis, error) {
		d.Trace = append(d.Trace, s.Key())
		return bogusNext{}, nil
	}

	fsm, err := CreateFSMWithState(Triage{}, data, tr)
	if err != nil {
		t.Fatalf("CreateFSMWithState: %v", err)
	}

	next, done, err := fsm.Step(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unhandled transition target type") {
		t.Fatalf("expected unhandled transition target error, got %v", err)
	}
	if done {
		t.Fatalf("unexpected done=true")
	}
	if _, ok := next.(Triage); !ok {
		t.Fatalf("expected state to remain Triage, got %T", next)
	}
}

func TestStepUnhandledCurrentStateType(t *testing.T) {
	fsm := &FSM[*testData]{
		state:       unknownStepState{},
		data:        &testData{},
		transitions: baseTransitions(),
	}

	_, done, err := fsm.Step(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unhandled state type") {
		t.Fatalf("expected unhandled state type error, got %v", err)
	}
	if done {
		t.Fatalf("unexpected done=true")
	}
}

type unknownStartState struct{}

func (unknownStartState) isState()    {}
func (unknownStartState) Key() string { return "unknown-start" }

type unknownStepState struct{}

func (unknownStepState) isState()    {}
func (unknownStepState) Key() string { return "unknown-step" }

func TestStateToMethods(t *testing.T) {
	if got := (ReportIssue{}).ToTriage(); got.Key() != "triage" {
		t.Fatalf("ReportIssue.ToTriage: got %q", got.Key())
	}
	if got := (Triage{}).ToRemoteDiagnosis(); got.Key() != "remote_diagnosis" {
		t.Fatalf("Triage.ToRemoteDiagnosis: got %q", got.Key())
	}
	if got := (Triage{}).ToOnSiteDispatch(); got.Key() != "on_site_dispatch" {
		t.Fatalf("Triage.ToOnSiteDispatch: got %q", got.Key())
	}
	if got := (RemoteDiagnosis{}).ToPartsOrdering(); got.Key() != "parts_ordering" {
		t.Fatalf("RemoteDiagnosis.ToPartsOrdering: got %q", got.Key())
	}
	if got := (RemoteDiagnosis{}).ToScheduleRepair(); got.Key() != "schedule_repair" {
		t.Fatalf("RemoteDiagnosis.ToScheduleRepair: got %q", got.Key())
	}
	if got := (RemoteDiagnosis{}).ToClosedUnrepairable(); got.Key() != "closed_unrepairable" {
		t.Fatalf("RemoteDiagnosis.ToClosedUnrepairable: got %q", got.Key())
	}
	if got := (OnSiteDispatch{}).ToPartsOrdering(); got.Key() != "parts_ordering" {
		t.Fatalf("OnSiteDispatch.ToPartsOrdering: got %q", got.Key())
	}
	if got := (OnSiteDispatch{}).ToScheduleRepair(); got.Key() != "schedule_repair" {
		t.Fatalf("OnSiteDispatch.ToScheduleRepair: got %q", got.Key())
	}
	if got := (PartsOrdering{}).ToWaitForParts(); got.Key() != "wait_for_parts" {
		t.Fatalf("PartsOrdering.ToWaitForParts: got %q", got.Key())
	}
	if got := (WaitForParts{}).ToPartsOrdering(); got.Key() != "parts_ordering" {
		t.Fatalf("WaitForParts.ToPartsOrdering: got %q", got.Key())
	}
	if got := (WaitForParts{}).ToScheduleRepair(); got.Key() != "schedule_repair" {
		t.Fatalf("WaitForParts.ToScheduleRepair: got %q", got.Key())
	}
	if got := (ScheduleRepair{}).ToPerformRepair(); got.Key() != "perform_repair" {
		t.Fatalf("ScheduleRepair.ToPerformRepair: got %q", got.Key())
	}
	if got := (PerformRepair{}).ToQualityCheck(); got.Key() != "quality_check" {
		t.Fatalf("PerformRepair.ToQualityCheck: got %q", got.Key())
	}
	if got := (QualityCheck{}).ToPerformRepair(); got.Key() != "perform_repair" {
		t.Fatalf("QualityCheck.ToPerformRepair: got %q", got.Key())
	}
	if got := (QualityCheck{}).ToCustomerConfirmation(); got.Key() != "customer_confirmation" {
		t.Fatalf("QualityCheck.ToCustomerConfirmation: got %q", got.Key())
	}
	if got := (CustomerConfirmation{}).ToClosedResolved(); got.Key() != "closed_resolved" {
		t.Fatalf("CustomerConfirmation.ToClosedResolved: got %q", got.Key())
	}
	if got := (CustomerConfirmation{}).ToClosedUnrepairable(); got.Key() != "closed_unrepairable" {
		t.Fatalf("CustomerConfirmation.ToClosedUnrepairable: got %q", got.Key())
	}
}

func TestPerformRepairQualityCheckCircleThreeTimesThenForward(t *testing.T) {
	data := &testData{}
	tr := baseTransitions()
	backCount := 0
	tr.OnQualityCheck = func(_ context.Context, d *testData, s QualityCheck) (CustomerConfirmationPerformRepair, error) {
		d.Trace = append(d.Trace, s.Key())
		if backCount < 3 {
			backCount++
			return s.ToPerformRepair(), nil
		}
		return s.ToCustomerConfirmation(), nil
	}

	fsm, err := CreateFSMWithState(ScheduleRepair{}, data, tr)
	if err != nil {
		t.Fatalf("CreateFSMWithState: %v", err)
	}

	final, err := fsm.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := final.(ClosedResolved); !ok {
		t.Fatalf("expected ClosedResolved final, got %T", final)
	}
	if backCount != 3 {
		t.Fatalf("expected 3 back transitions to perform_repair, got %d", backCount)
	}

	trace := strings.Join(data.Trace, ">")
	want := "schedule_repair>perform_repair>quality_check>perform_repair>quality_check>perform_repair>quality_check>perform_repair>quality_check>customer_confirmation>closed_resolved"
	if trace != want {
		t.Fatalf("trace mismatch\\nwant: %s\\n got: %s", want, trace)
	}
}

func TestValidateMissingRequiredTransitions(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Transitions[*testData])
		want string
	}{
		{"OnCustomerConfirmation", func(tr *Transitions[*testData]) { tr.OnCustomerConfirmation = nil }, "missing transition OnCustomerConfirmation"},
		{"OnOnSiteDispatch", func(tr *Transitions[*testData]) { tr.OnOnSiteDispatch = nil }, "missing transition OnOnSiteDispatch"},
		{"OnPartsOrdering", func(tr *Transitions[*testData]) { tr.OnPartsOrdering = nil }, "missing transition OnPartsOrdering"},
		{"OnPerformRepair", func(tr *Transitions[*testData]) { tr.OnPerformRepair = nil }, "missing transition OnPerformRepair"},
		{"OnQualityCheck", func(tr *Transitions[*testData]) { tr.OnQualityCheck = nil }, "missing transition OnQualityCheck"},
		{"OnRemoteDiagnosis", func(tr *Transitions[*testData]) { tr.OnRemoteDiagnosis = nil }, "missing transition OnRemoteDiagnosis"},
		{"OnReportIssue", func(tr *Transitions[*testData]) { tr.OnReportIssue = nil }, "missing transition OnReportIssue"},
		{"OnScheduleRepair", func(tr *Transitions[*testData]) { tr.OnScheduleRepair = nil }, "missing transition OnScheduleRepair"},
		{"OnTriage", func(tr *Transitions[*testData]) { tr.OnTriage = nil }, "missing transition OnTriage"},
		{"OnWaitForParts", func(tr *Transitions[*testData]) { tr.OnWaitForParts = nil }, "missing transition OnWaitForParts"},
		{"OnClosedResolved", func(tr *Transitions[*testData]) { tr.OnClosedResolved = nil }, "missing transition OnClosedResolved"},
		{"OnClosedUnrepairable", func(tr *Transitions[*testData]) { tr.OnClosedUnrepairable = nil }, "missing transition OnClosedUnrepairable"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := baseTransitions()
			tc.mut(&tr)
			err := tr.Validate()
			if err == nil || err.Error() != tc.want {
				t.Fatalf("Validate() error mismatch: got %v want %q", err, tc.want)
			}
		})
	}
}

func TestNewStateAllKnownKeys(t *testing.T) {
	keys := []string{
		"closed_resolved",
		"closed_unrepairable",
		"customer_confirmation",
		"on_site_dispatch",
		"parts_ordering",
		"perform_repair",
		"quality_check",
		"remote_diagnosis",
		"report_issue",
		"schedule_repair",
		"triage",
		"wait_for_parts",
	}
	for _, key := range keys {
		st, err := NewState(key)
		if err != nil {
			t.Fatalf("NewState(%q): %v", key, err)
		}
		if st.Key() != key {
			t.Fatalf("NewState(%q) key mismatch: got %q", key, st.Key())
		}
	}
}

func TestBeforeTransitionAllTargets(t *testing.T) {
	data := &testData{}
	called := map[string]int{}
	mark := func(name string) func(context.Context, *testData) error {
		return func(_ context.Context, _ *testData) error {
			called[name]++
			return nil
		}
	}
	f := &FSM[*testData]{
		data: data,
		transitions: Transitions[*testData]{
			BeforeClosedResolved:       mark("closed_resolved"),
			BeforeClosedUnrepairable:   mark("closed_unrepairable"),
			BeforeCustomerConfirmation: mark("customer_confirmation"),
			BeforeOnSiteDispatch:       mark("on_site_dispatch"),
			BeforePartsOrdering:        mark("parts_ordering"),
			BeforePerformRepair:        mark("perform_repair"),
			BeforeQualityCheck:         mark("quality_check"),
			BeforeRemoteDiagnosis:      mark("remote_diagnosis"),
			BeforeReportIssue:          mark("report_issue"),
			BeforeScheduleRepair:       mark("schedule_repair"),
			BeforeTriage:               mark("triage"),
			BeforeWaitForParts:         mark("wait_for_parts"),
		},
	}

	targets := []state{
		ClosedResolved{},
		ClosedUnrepairable{},
		CustomerConfirmation{},
		OnSiteDispatch{},
		PartsOrdering{},
		PerformRepair{},
		QualityCheck{},
		RemoteDiagnosis{},
		ReportIssue{},
		ScheduleRepair{},
		Triage{},
		WaitForParts{},
	}
	for _, target := range targets {
		if err := f.beforeTransition(context.Background(), target); err != nil {
			t.Fatalf("beforeTransition(%T): %v", target, err)
		}
	}

	for _, name := range []string{
		"closed_resolved", "closed_unrepairable", "customer_confirmation", "on_site_dispatch",
		"parts_ordering", "perform_repair", "quality_check", "remote_diagnosis",
		"report_issue", "schedule_repair", "triage", "wait_for_parts",
	} {
		if called[name] != 1 {
			t.Fatalf("expected hook %s to run once, got %d", name, called[name])
		}
	}
}

func TestTypeKeyAndMarkerMethods(t *testing.T) {
	(ClosedResolved{}).isState()
	(ClosedResolved{}).isClosedResolvedClosedUnrepairable()
	(ClosedUnrepairable{}).isState()
	(ClosedUnrepairable{}).isClosedResolvedClosedUnrepairable()
	(ClosedUnrepairable{}).isClosedUnrepairablePartsOrderingScheduleRepair()
	(CustomerConfirmation{}).isState()
	(CustomerConfirmation{}).isCustomerConfirmationPerformRepair()
	(OnSiteDispatch{}).isState()
	(OnSiteDispatch{}).isOnSiteDispatchRemoteDiagnosis()
	(PartsOrdering{}).isState()
	(PartsOrdering{}).isClosedUnrepairablePartsOrderingScheduleRepair()
	(PartsOrdering{}).isPartsOrderingScheduleRepair()
	(PerformRepair{}).isState()
	(PerformRepair{}).isCustomerConfirmationPerformRepair()
	(QualityCheck{}).isState()
	(RemoteDiagnosis{}).isState()
	(RemoteDiagnosis{}).isOnSiteDispatchRemoteDiagnosis()
	(ReportIssue{}).isState()
	(ScheduleRepair{}).isState()
	(ScheduleRepair{}).isClosedUnrepairablePartsOrderingScheduleRepair()
	(ScheduleRepair{}).isPartsOrderingScheduleRepair()
	(Triage{}).isState()
	(WaitForParts{}).isState()

	keys := []state{
		ClosedResolved{}, ClosedUnrepairable{}, CustomerConfirmation{}, OnSiteDispatch{},
		PartsOrdering{}, PerformRepair{}, QualityCheck{}, RemoteDiagnosis{},
		ReportIssue{}, ScheduleRepair{}, Triage{}, WaitForParts{},
	}
	for _, st := range keys {
		if st.Key() == "" {
			t.Fatalf("empty key for %T", st)
		}
	}
}

func TestIsKnownState(t *testing.T) {
	cases := []struct {
		s    state
		want bool
	}{
		{ClosedResolved{}, true},
		{ClosedUnrepairable{}, true},
		{CustomerConfirmation{}, true},
		{OnSiteDispatch{}, true},
		{PartsOrdering{}, true},
		{PerformRepair{}, true},
		{QualityCheck{}, true},
		{RemoteDiagnosis{}, true},
		{ReportIssue{}, true},
		{ScheduleRepair{}, true},
		{Triage{}, true},
		{WaitForParts{}, true},
		{unknownStepState{}, false},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%T", tc.s), func(t *testing.T) {
			if got := isKnownState(tc.s); got != tc.want {
				t.Fatalf("isKnownState(%T)=%v want %v", tc.s, got, tc.want)
			}
		})
	}
}
