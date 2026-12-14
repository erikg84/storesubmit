package main

import "testing"

func TestReleaseAutomationPassthroughsAreRegistered(t *testing.T) {
	root := newRootCmd()
	for _, name := range []string{"release", "build", "sign", "version", "project", "keystore", "onboard", "jobs", "self", "docs", "guide", "history", "diagnose"} {
		c, _, err := root.Find([]string{name})
		if err != nil || c == root {
			t.Errorf("storesubmit lacks the %s pass-through", name)
			continue
		}
		if !c.DisableFlagParsing {
			t.Errorf("%s must forward every flag to appctl", name)
		}
	}
}
