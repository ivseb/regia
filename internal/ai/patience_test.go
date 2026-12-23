package ai

import (
	"context"
	"errors"
	"testing"
	"time"
)

type slowProvider struct {
	Provider
	limits chan time.Duration
}

func (p slowProvider) Chat(ctx context.Context, _ Request) (*Response, error) {
	end, _ := ctx.Deadline()
	p.limits <- time.Until(end)
	return &Response{}, nil
}

// Un modello della rete interna ha più tempo per ogni chiamata; uno esterno il tempo configurato.
func TestLocalCallsHaveMoreTime(t *testing.T) {
	s := New(Options{Timeout: time.Minute})
	p := slowProvider{limits: make(chan time.Duration, 1)}
	for _, c := range []struct {
		local    bool
		min, max time.Duration
	}{{false, 50 * time.Second, time.Minute}, {true, 9 * time.Minute, localCallTime}} {
		if _, _, err := s.answer(context.Background(), &Target{Provider: &ProviderRow{Local: c.local}}, p, Request{}, CallMeta{}, nil); err != nil {
			t.Fatal(err)
		}
		if got := <-p.limits; got < c.min || got > c.max {
			t.Errorf("locale %v: tempo %v", c.local, got)
		}
	}
}

func TestDown(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{&ProviderError{Code: "network"}, true},
		{&ProviderError{Code: "provider_down", Status: 503}, true},
		{&ProviderError{Code: "auth", Status: 401}, false},
		{context.DeadlineExceeded, false},
		{errors.New("altro"), false},
		{nil, false},
	} {
		if Down(c.err) != c.want {
			t.Errorf("Down(%v) != %v", c.err, c.want)
		}
	}
}
