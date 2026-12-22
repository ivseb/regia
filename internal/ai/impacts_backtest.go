package ai

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/engine"
	"regia/internal/platform/db"
)

// ImpactsBacktestRow è il confronto su una richiesta.
type ImpactsBacktestRow struct {
	Request  string   `json:"request"`
	Title    string   `json:"title"`
	Truth    []string `json:"truth"`
	Proposed []string `json:"proposed"`
	Found    []string `json:"found"`
	Missed   []string `json:"missed"`
	Extra    []string `json:"extra"`
	CostUSD  float64  `json:"cost_usd"`
	Error    string   `json:"error,omitempty"`
}

// ImpactsBacktest è il riepilogo della prova all'indietro.
type ImpactsBacktest struct {
	Model      string `json:"model"`
	Requests   int    `json:"requests"`
	WithErrors int    `json:"with_errors"`
	Truth      int    `json:"truth"`
	Proposed   int    `json:"proposed"`
	Found      int    `json:"found"`
	// Recall: impatti veri trovati su impatti veri; Precision: proposti veri su proposti.
	Recall       *float64             `json:"recall"`
	Precision    *float64             `json:"precision"`
	CostUSD      float64              `json:"cost_usd"`
	InputTokens  int64                `json:"input_tokens"`
	OutputTokens int64                `json:"output_tokens"`
	Stopped      string               `json:"stopped,omitempty"` // codice dell'errore che ha fermato la prova (budget)
	Rows         []ImpactsBacktestRow `json:"rows"`
	Text         string               `json:"text"`
}

// BacktestImpacts prova la funzione sulle richieste che hanno già impatti (le più recenti, al
// massimo limit, 20 se zero): nasconde gli impatti, chiede la proposta e la confronta. Non salva
// proposte; le chiamate si registrano con la funzione «impacts_backtest». Legge con i permessi di chi
// la lancia.
func (s *Service) BacktestImpacts(ctx context.Context, tenantID string, actor engine.Actor, lang string, limit int) (*ImpactsBacktest, error) {
	if actor.MemberID == "" || s.o.Tools == nil || s.o.Tools.Engine == nil || s.o.Tools.Arch == nil {
		return nil, ErrForbidden
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > impBacktestMax {
		return nil, invalid("limit", "ai.backtest_limit", "al massimo 100 richieste per prova")
	}
	keys, err := s.backtestRequestIDs(ctx, tenantID, actor, limit)
	if err != nil {
		return nil, err
	}
	out := &ImpactsBacktest{Rows: []ImpactsBacktestRow{}}
	for _, id := range keys {
		if ctx.Err() != nil {
			out.Stopped = "cancelled"
			break
		}
		o, err := s.proposeImpacts(ctx, tenantID, actor, lang, id, true)
		if err != nil {
			if s.addBacktestFailure(ctx, tenantID, id, err, out) {
				break
			}
			continue
		}
		addBacktestResult(out, o)
	}
	if out.Truth > 0 {
		v := float64(out.Found) / float64(out.Truth)
		out.Recall = &v
	}
	if out.Proposed > 0 {
		v := float64(out.Found) / float64(out.Proposed)
		out.Precision = &v
	}
	out.Text = out.text()
	return out, nil
}

// backtestRequestIDs sceglie le richieste con impatti che la persona legge, al massimo limit.
func (s *Service) backtestRequestIDs(ctx context.Context, tenantID string, actor engine.Actor, limit int) ([]string, error) {
	var keys []string
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		// Prima la funzione: senza modello la prova non parte.
		if _, _, err := s.Resolve(ctx, tx, FeatureImpacts); err != nil {
			return err
		}
		ids, err := aisql.New(tx).BacktestRequests(ctx, int64(limit*2))
		if err != nil {
			return err
		}
		for _, id := range ids {
			if ok, err := s.o.Tools.Engine.CanRead(ctx, tx, actor, id); err != nil {
				return err
			} else if ok && len(keys) < limit {
				keys = append(keys, id)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return keys, nil
}

// addBacktestFailure registra la riga di una richiesta fallita; true se la prova va fermata (budget o modello non disponibile).
func (s *Service) addBacktestFailure(ctx context.Context, tenantID, id string, err error, out *ImpactsBacktest) bool {
	row := ImpactsBacktestRow{Request: id, Error: errCode(err)}
	_ = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		r, err := aisql.New(tx).ElementRefAndTitle(ctx, id)
		// Se la richiesta non si legge, o non ha ancora un riferimento, la riga resta identificata dall'id.
		if err == nil && r.Ref != nil {
			row.Request, row.Title = *r.Ref, r.Title
		}
		return err
	})
	out.Rows = append(out.Rows, row)
	out.WithErrors++
	var ae *Error
	if errors.As(err, &ae) && (ae.Code == ErrBudget.Code || ae.Code == ErrBudgetCall.Code || ae.Code == ErrDisabled.Code || ae.Code == ErrNotConfigured.Code) {
		out.Stopped = ae.Code
		return true
	}
	return false
}

// addBacktestResult confronta le proposte con gli impatti veri e somma i conteggi e il consumo.
func addBacktestResult(out *ImpactsBacktest, o *impOutcome) {
	out.Model = o.model
	row := ImpactsBacktestRow{Request: o.request.Key, Title: o.request.Title, CostUSD: o.cost,
		Truth: []string{}, Proposed: []string{}, Found: []string{}, Missed: []string{}, Extra: []string{}}
	proposed := map[string]bool{}
	for _, p := range o.proposals {
		proposed[p.ApplicationID] = true
		row.Proposed = append(row.Proposed, p.ApplicationKey)
		if slices.Contains(o.truth, p.ApplicationID) {
			row.Found = append(row.Found, p.ApplicationKey)
		} else {
			row.Extra = append(row.Extra, p.ApplicationKey)
		}
	}
	for _, id := range o.truth {
		k := o.keys[id]
		if k == "" {
			k = "?" // applicazione che la persona non vede o dismessa
		}
		row.Truth = append(row.Truth, k)
		if !proposed[id] {
			row.Missed = append(row.Missed, k)
		}
	}
	out.Requests++
	out.Truth += len(row.Truth)
	out.Proposed += len(row.Proposed)
	out.Found += len(row.Found)
	out.CostUSD += o.cost
	out.InputTokens += o.in
	out.OutputTokens += o.out
	out.Rows = append(out.Rows, row)
}

func errCode(err error) string {
	var ae *Error
	var pe *ProviderError
	switch {
	case errors.As(err, &ae):
		return ae.Code
	case errors.As(err, &pe):
		return "ai.provider_error:" + pe.Code
	case errors.Is(err, engine.ErrNotFound), errors.Is(err, engine.ErrForbidden):
		return "not_found"
	}
	return "error"
}

func pct(p *float64) string {
	if p == nil {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", *p*100)
}

// text è il riepilogo testuale della prova.
func (b *ImpactsBacktest) text() string {
	var w strings.Builder
	model := b.Model
	if model == "" {
		model = "—"
	}
	fmt.Fprintf(&w, "Prova all'indietro degli impatti proposti (funzione «impacts», modello %s)\n", model)
	fmt.Fprintf(&w, "Richieste provate: %d (con errori: %d)\n", b.Requests, b.WithErrors)
	fmt.Fprintf(&w, "Impatti veri: %d · proposti: %d · trovati: %d\n", b.Truth, b.Proposed, b.Found)
	fmt.Fprintf(&w, "Richiamo (recall): %s · precisione (precision): %s\n", pct(b.Recall), pct(b.Precision))
	fmt.Fprintf(&w, "Costo stimato: %.4f $ · token: %d in ingresso, %d in uscita\n", b.CostUSD, b.InputTokens, b.OutputTokens)
	if b.Stopped != "" {
		fmt.Fprintf(&w, "Prova interrotta: %s\n", b.Stopped)
	}
	if len(b.Rows) > 0 {
		w.WriteString("\nPer richiesta:\n")
	}
	list := func(v []string) string {
		if len(v) == 0 {
			return "nessuno"
		}
		return strings.Join(v, ", ")
	}
	for _, r := range b.Rows {
		if r.Error != "" {
			fmt.Fprintf(&w, "- %s «%s»: errore %s\n", r.Request, r.Title, r.Error)
			continue
		}
		fmt.Fprintf(&w, "- %s «%s»: veri %d, proposti %d, trovati %d · mancati: %s · in più: %s\n",
			r.Request, r.Title, len(r.Truth), len(r.Proposed), len(r.Found), list(r.Missed), list(r.Extra))
	}
	return w.String()
}
