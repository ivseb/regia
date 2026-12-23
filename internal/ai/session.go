package ai

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/masking"
	"regia/internal/engine"
	"regia/internal/platform/db"
)

// Session è una serie di richieste per la stessa funzione, a nome della stessa persona. I dati personali si
// mascherano all'uscita e tornano leggibili nelle risposte; chi la usa vede solo i testi veri.
type Session struct {
	service *Service
	target  *Target
	mask    *masking.Masker
	meta    CallMeta
}

// OpenSession sceglie il modello di una funzione con le impostazioni dell'organizzazione.
func (s *Service) OpenSession(ctx context.Context, tenantID string, actor engine.Actor, feature string) (*Session, error) {
	if actor.MemberID == "" {
		return nil, ErrForbidden
	}
	x := &Session{service: s, meta: CallMeta{TenantID: tenantID, Actor: actor}}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) (err error) {
		x.target, x.mask, err = s.cardTarget(ctx, tx, feature)
		return err
	})
	return x, err
}

// Now è l'ora del servizio.
func (x *Session) Now() time.Time { return x.service.o.Now() }

// Estimate è il costo minimo di una richiesta: quello di ciò che si invia.
func (x *Session) Estimate(req Request) float64 {
	return Cost(x.target.Provider, x.target.Model, EstimateTokens(req), 0)
}

// Call invia la richiesta e restituisce la risposta con il suo costo.
func (x *Session) Call(ctx context.Context, req Request) (*Response, float64, error) {
	masked := make([]Message, len(req.Messages))
	for i, m := range req.Messages {
		m.Text = x.mask.Mask(m.Text)
		results := make([]ToolResult, len(m.ToolResults))
		for j, r := range m.ToolResults {
			r.Content = x.mask.Mask(r.Content)
			results[j] = r
		}
		m.ToolResults = results
		calls := make([]ToolCall, len(m.ToolCalls))
		for j, c := range m.ToolCalls {
			c.Input = json.RawMessage(x.mask.Mask(string(c.Input)))
			calls[j] = c
		}
		m.ToolCalls = calls
		masked[i] = m
	}
	req.Messages = masked
	resp, err := x.service.Call(ctx, x.target, req, x.meta)
	if err != nil {
		return nil, 0, err
	}
	resp.Message.Text = x.mask.Unmask(resp.Message.Text)
	for i, c := range resp.Message.ToolCalls {
		resp.Message.ToolCalls[i].Input = json.RawMessage(x.mask.Unmask(string(c.Input)))
	}
	return resp, CostCached(x.target.Provider, x.target.Model, resp.InputTokens, resp.CacheReadTokens, resp.CacheWriteTokens, resp.OutputTokens), nil
}

// ParseObject legge l'oggetto JSON contenuto in una risposta del modello.
func ParseObject(text string, out any) error { return parseJSONObject(text, out) }
