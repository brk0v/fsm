package simple

//go:generate go run ../../cmd/gofsm-gen-fsm -in fsm.textproto -out fsm_gen.go -pkg simple
//go:generate go run ../../cmd/gofsm-graph -in fsm.textproto -out graph
