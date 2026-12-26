// Package discovery è il lavoro dell'AI in una Discovery: legge le fonti, riordina gli argomenti, prepara gli
// incontri, risponde alle domande e cerca nel codice del prodotto. Restituisce proposte: non salva niente.
package discovery

import (
	"context"
	"net/http"
	"strings"
	"time"

	"regia/internal/ai"
	"regia/internal/engine"
)

// ErrBudget: la chiamata porterebbe la Discovery oltre la spesa massima del mese.
var ErrBudget = &ai.Error{Status: http.StatusConflict, Code: "ai.discovery_budget", Msg: "Questa Discovery ha raggiunto la spesa massima del mese. Si continua a mano, oppure chi la gestisce alza il limite in «Incontri e materiale»."}

// ErrAnswer: la risposta non aveva la forma richiesta, nemmeno alla seconda volta.
var ErrAnswer = &ai.Error{Status: http.StatusBadGateway, Code: "ai.discovery_answer", Msg: "La risposta dell’AI non era utilizzabile. Riprova."}

// Assistant usa i modelli configurati dall'organizzazione.
type Assistant struct {
	Models *ai.Service
}

// Run è un lavoro dell'AI su una Discovery. Room è quanto si può ancora spendere nel mese; Cost e Tokens crescono a
// ogni chiamata e valgono anche se il lavoro fallisce a metà.
type Run struct {
	TenantID string
	Actor    engine.Actor
	Lang     string
	Room     float64
	Cost     float64
	Tokens   int64
}

// spend controlla che la richiesta stia nella spesa rimasta, la fa e ne somma il costo.
func (r *Run) spend(ctx context.Context, s *ai.Session, req ai.Request) (*ai.Response, error) {
	if r.Cost+s.Estimate(req) >= r.Room {
		return nil, ErrBudget
	}
	resp, cost, err := s.Call(ctx, req)
	if err != nil {
		return nil, err
	}
	r.Tokens += resp.InputTokens + resp.OutputTokens
	r.Cost += cost
	return resp, nil
}

// prompt è una richiesta che si aspetta un oggetto JSON.
type prompt struct {
	feature, system, text string
	maxTokens             int
	// brief: basta poco ragionamento, come per ricavare i punti da un testo.
	brief bool
}

// object fa la richiesta e legge l'oggetto JSON della risposta in out. Una risposta illeggibile si richiede una volta sola.
func (a *Assistant) object(ctx context.Context, run *Run, p prompt, out any) error {
	s, err := a.Models.OpenSession(ctx, run.TenantID, run.Actor, p.feature)
	if err != nil {
		return err
	}
	req := ai.Request{Brief: p.brief, System: systemText(p.system, run.Lang, s.Now()), MaxTokens: p.maxTokens,
		Messages: []ai.Message{{Role: ai.RoleUser, Text: p.text}}}
	for range 2 {
		resp, err := run.spend(ctx, s, req)
		if err != nil {
			return err
		}
		if resp.Stop != ai.StopRefusal && ai.ParseObject(resp.Message.Text, out) == nil {
			return nil
		}
	}
	return ErrAnswer
}

// Il giorno di riferimento viene dall'orologio del servizio: i documenti parlano spesso di date passate o previste.
func systemText(rules, lang string, now time.Time) string {
	language := "italiano"
	if strings.HasPrefix(lang, "en") {
		language = "inglese"
	}
	return rules + "\nScrivi in " + language + ". Oggi è il " + now.UTC().Format(time.DateOnly) + " (UTC)."
}
