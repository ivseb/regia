package ai

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/queue"
	"regia/internal/platform/db"
)

const (
	// localCallTime è il tempo di una chiamata a un modello della rete interna, più lento di un servizio esterno.
	localCallTime = 10 * time.Minute
	// localPatience è quanto può durare in tutto una richiesta di una persona, attesa in coda compresa.
	localPatience = 15 * time.Minute
	// answerMargin: dopo il modello restano da scrivere l'esito e la risposta.
	answerMargin = time.Minute
)

// QueueFor dice se una richiesta del membro sta aspettando un modello della rete interna.
func (s *Service) QueueFor(tenantID, memberID string) queue.Place {
	return s.lines.Of(tenantID, memberID)
}

// callTime è il tempo massimo di una chiamata al fornitore.
func (s *Service) callTime(p *ProviderRow) time.Duration {
	if p.Local {
		return max(s.o.Timeout, localCallTime)
	}
	return s.o.Timeout
}

// TimeFor è quanto può durare una richiesta di una persona: il tempo abituale, o di più se l'organizzazione usa un
// modello della rete interna, più lento e con una coda.
func (s *Service) TimeFor(ctx context.Context, tenantID string, usual time.Duration) time.Duration {
	local := false
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		st, err := LoadSettings(ctx, tx)
		if err == nil && st.Enabled {
			local, err = s.usesLocal(ctx, tx, st)
		}
		return err
	})
	if err != nil {
		s.o.Log.Warn("tempo delle richieste AI", "error", err)
	}
	if local {
		return max(usual, localPatience)
	}
	return usual
}

// usesLocal dice se un livello o una funzione usa un fornitore della rete interna.
func (s *Service) usesLocal(ctx context.Context, tx pgx.Tx, st Settings) (bool, error) {
	used := []string{st.Fast.ProviderID, st.Deep.ProviderID}
	for _, r := range st.Routes {
		used = append(used, r.ProviderID)
	}
	list, err := s.listProviders(ctx, tx)
	return slices.ContainsFunc(list, func(p ProviderRow) bool { return p.Local && slices.Contains(used, p.ID) }), err
}
