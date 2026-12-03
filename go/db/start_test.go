package db

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestConnectWaitGivesUpWithoutTheSecret(t *testing.T) {
	dsn := "postgres://someone:not-a-real-password@127.0.0.1:1/nothing?sslmode=disable&connect_timeout=1"
	start := time.Now()
	_, err := ConnectWait(context.Background(), dsn, 1500*time.Millisecond)
	if err == nil {
		t.Fatal("connected to nothing")
	}
	if strings.Contains(err.Error(), "not-a-real-password") {
		t.Fatalf("error leaks the password: %v", err)
	}
	if time.Since(start) < time.Second {
		t.Fatalf("did not retry: %v", time.Since(start))
	}
}
