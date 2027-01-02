package discovery

import (
	"context"
	"testing"
	"testing/synctest"

	dsc "regia/internal/modules/discovery"
)

// Con una risposta immediata il salvataggio può iniziare prima che il controllo
// dell'attesa abbia fatto il primo passo. Il rilevatore di corse verifica i due accessi.
func TestFastAnswerWatcherIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		run := assistRun{e: &discoveryEnv{ctx: ctx}}
		run.startWatch(ctx, cancel, dsc.ExchangeRef{})
		cancel()
		run.e.ctx = context.WithoutCancel(ctx)
		run.e.off = map[string]bool{}
	})
}
