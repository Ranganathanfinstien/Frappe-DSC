package main

import (
	"testing"
	"time"
)

func TestCertLifetime(t *testing.T) {
	if got := certLifetime("darwin"); got > 825*24*time.Hour {
		t.Errorf("darwin lifetime %v exceeds Apple's 825-day limit", got)
	}
	if got := certLifetime("linux"); got < 9*365*24*time.Hour {
		t.Errorf("linux lifetime changed: %v", got)
	}
}
