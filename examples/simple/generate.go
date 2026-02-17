package simple

//go:generate go run ../../cmd/fsm-gen-fsm -in fsm.textproto -out fsm_gen.go -pkg simple

/*
 * Uncomment to generate graphs: need graphviz library
 *  - Ubuntu: sudo apt-get install graphviz
 *  - macOS: brew install graphviz
 *
//go:generate go run ../../cmd/fsm-graph -in fsm.textproto -out graph
*/
