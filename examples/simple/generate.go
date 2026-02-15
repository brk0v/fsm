package simple

//go:generate go run ../../cmd/gofsm-gen-fsm -in fsm.textproto -out fsm_gen.go -pkg simple

/*
 * Uncomment to generate graphs: need graphviz library
 *  - Ubuntu: sudo apt-get install graphviz
 *  - macOS: brew install graphviz
 *
//go:generate go run ../../cmd/gofsm-graph -in fsm.textproto -out graph
*/
