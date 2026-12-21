package main_test

import (
	main "ard/cmd/serve"
	"context"
	"errors"
	"testing"
)

func validConfigENVs() []string {
	return []string{
		"ARD_DATAPATH=/agent",
	}
}

func TestDI(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // config drops on a first run operation

	if err := main.Run(ctx, validConfigENVs()); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("di failed: %v", err)
	}
}
