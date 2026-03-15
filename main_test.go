package main

import "testing"

func TestMainCallsRunCmd(t *testing.T) {
	previous := runCmd
	called := false

	runCmd = func() {
		called = true
	}
	defer func() { runCmd = previous }()

	main()

	if !called {
		t.Fatal("main() did not call runCmd")
	}
}
