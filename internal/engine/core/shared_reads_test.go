package core

import (
	"context"
	"errors"
	"testing"
)

type sharedTestKey struct{}

func TestSharedReadLoadsOnce(t *testing.T) {
	calls := 0
	load := func() (int, error) { calls++; return calls, nil }
	read := func(ctx context.Context) int {
		v, err := SharedRead(ctx, sharedTestKey{}, load)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if read(context.Background()) != 1 || read(context.Background()) != 2 {
		t.Fatal("senza letture condivise ogni chiamata deve rileggere")
	}
	ctx := WithSharedReads(context.Background())
	if first, second := read(ctx), read(ctx); first != 3 || second != 3 {
		t.Fatal("con le letture condivise la seconda chiamata deve riusare la prima")
	}
	if read(WithSharedReads(ctx)) != 4 {
		t.Fatal("un giro nuovo deve rileggere")
	}
}

func TestSharedReadDoesNotKeepErrors(t *testing.T) {
	ctx := WithSharedReads(context.Background())
	if _, err := SharedRead(ctx, sharedTestKey{}, func() (int, error) { return 0, errors.New("caduta") }); err == nil {
		t.Fatal("errore perso")
	}
	if v, err := SharedRead(ctx, sharedTestKey{}, func() (int, error) { return 7, nil }); err != nil || v != 7 {
		t.Fatalf("dopo un errore si rilegge: %d %v", v, err)
	}
}
