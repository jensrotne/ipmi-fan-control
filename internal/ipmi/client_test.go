package ipmi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fake-ipmitool")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0755); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestClientReportsCommandFailure(t *testing.T) {
	c := Client{Path: script(t, "echo failed >&2\nexit 7\n"), Timeout: time.Second}
	if err := c.SetFan(context.Background(), 1, 0x12); err == nil {
		t.Fatal("expected command failure")
	}
}
func TestClientReportsTimeout(t *testing.T) {
	c := Client{Path: script(t, "sleep 1\n"), Timeout: 10 * time.Millisecond}
	if err := c.SetFan(context.Background(), 1, 0x12); err == nil {
		t.Fatal("expected timeout")
	}
}
