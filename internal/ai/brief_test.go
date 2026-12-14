package ai

import (
	"context"
	"errors"
	"strings"
	"testing"

	"regia/internal/engine"
)

func TestBriefInput(t *testing.T) {
	input := BriefInput{Tenant: "t", Sources: []BriefSource{{1, "Aggiornare i pagamenti"}}, Apps: []BriefApp{{Key: "A-1", Refs: []int{1}}}}
	if !input.valid() {
		t.Fatal("valid input rejected")
	}
	input.Apps[0].Refs = []int{2}
	if input.valid() {
		t.Fatal("unknown source accepted")
	}
	input.Apps = nil
	input.Sources[0].Text = strings.Repeat("è", 483)
	if input.valid() {
		t.Fatal("oversized source accepted")
	}
	input.Sources = []BriefSource{{1, "a"}, {1, "b"}}
	if input.valid() {
		t.Fatal("duplicate id accepted")
	}
}

func TestBriefScope(t *testing.T) {
	s := &Service{}
	actor := engine.Actor{MemberID: "m", Permissions: []string{"portal.submit"}}
	input := BriefInput{Tenant: "other", Sources: []BriefSource{{1, "A"}}}
	check := func() {
		t.Helper()
		if _, err := s.Brief(context.Background(), "t", actor, input); !errors.Is(err, ErrForbidden) {
			t.Errorf("want forbidden, got %v", err)
		}
	}
	check()
	input.Tenant = "t"
	input.Apps = []BriefApp{{Key: "A-1", Refs: []int{1}}}
	check()
	input.Apps = nil
	actor.Permissions = nil
	check()
	actor.Permissions = []string{"*"}
	actor.MemberID = ""
	check()
}
