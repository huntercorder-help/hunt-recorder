package platform

import "testing"

// Runs on GitHub's Windows machine, under a name of its own.
func TestAutoStart(t *testing.T) {
	autoStartName = "Hunt Recorder test"
	defer SetAutoStart(false)
	if s := AutoStart(); s != AutoStartOff {
		t.Fatalf("before: %q", s)
	}
	if err := SetAutoStart(false); err != nil {
		t.Errorf("switching off what is off: %v", err)
	}
	if err := SetAutoStart(true); err != nil {
		t.Fatal(err)
	}
	if s := AutoStart(); s != AutoStartOn {
		t.Errorf("on: %q", s)
	}
	if err := SetAutoStart(false); err != nil {
		t.Fatal(err)
	}
	if s := AutoStart(); s != AutoStartOff {
		t.Errorf("off again: %q", s)
	}
}
