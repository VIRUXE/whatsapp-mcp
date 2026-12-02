package main

import (
	"context"
	"testing"
	"time"
)

func TestTypeForZeroReturnsAtOnce(t *testing.T) {
	start := time.Now()
	typeFor(context.Background(), nil, "351900000000", 0)
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("typeFor(0) waited")
	}
}
