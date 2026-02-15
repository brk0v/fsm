package simple

//go:generate go run ../../cmd/gosm-gen -in fsm.textproto -out fsm_gen.go -pkg simple
//go:generate go run ../../cmd/fsm-graph -in fsm.textproto -out graph
