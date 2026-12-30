package main_test

import (
	main "ard"
	"context"
	"errors"
	"testing"
)

func validConfigENVs(t *testing.T) []string {
	t.Helper()
	return []string{
		"ARD_DATAPATH=" + t.TempDir(),
	}
}

func TestDI(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // config drops on a first run operation

	if err := main.Run(ctx, validConfigENVs(t)); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("di failed: %v", err)
	}
}
