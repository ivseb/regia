package main

import (
	"context"
	"testing"
	"time"
)

func TestWorkerAdmission(t *testing.T) {
	jobs := workers{ctx: t.Context()}
	ran := make(chan time.Duration, 3)
	run := func(_ context.Context, interval time.Duration) { ran <- interval }
	if jobs.start(time.Minute, run) {
		t.Fatal("lavoro avviato sulla replica solo HTTP")
	}
	jobs.enabled = true
	if jobs.start(0, run) {
		t.Fatal("lavoro avviato con intervallo zero")
	}
	if !jobs.start(17*time.Second, run) {
		t.Fatal("lavoro ignorato")
	}
	select {
	case interval := <-ran:
		if interval != 17*time.Second {
			t.Fatalf("intervallo %v", interval)
		}
	case <-time.After(time.Second):
		t.Fatal("lavoro non eseguito")
	}
}
