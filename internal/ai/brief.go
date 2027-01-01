package ai

import (
	"context"
	_ "embed"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"regia/internal/ai/masking"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/platform/db"
)

//go:embed brief.txt
var briefPrompt string

// BriefInput contains bounded excerpts supplied by the caller. No file, tool call,
// database lookup by a model-generated key, or automatic write is involved.
type BriefInput struct {
	Project bool          `json:"project,omitempty"`
	Tenant  string        `json:"tenant"`
	Sources []BriefSource `json:"sources"`
	Apps    []BriefApp    `json:"apps"`
}

// BriefSource è un estratto di testo numerato che il chiamante dà alla proposta; il modello cita gli estratti per ID, mai per contenuto.
type BriefSource struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

// BriefApp è un applicativo del catalogo passato alla proposta d'impatto: il modello decide se le fonti ne chiedono la modifica, la verifica o l'esclusione e cita il passaggio tra gli estratti indicati in Refs (BriefSource.ID).
type BriefApp struct {
	Key   string `json:"key"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	About string `json:"about"`
	Match string `json:"match"`
	Via   string `json:"via,omitempty"`
	Refs  []int  `json:"refs"`
}

func (in BriefInput) valid() bool {
	if len(in.Sources) < 1 || len(in.Sources) > 68 || len(in.Apps) > 20 {
		return false
	}
	ids := map[int]bool{}
	total := 0
	for _, s := range in.Sources {
		n := utf8.RuneCountInString(s.Text)
		total += n
		if s.ID < 1 || ids[s.ID] || n > 482 || strings.TrimSpace(s.Text) == "" || total > 16800 {
			return false
		}
		ids[s.ID] = true
	}
	keys := map[string]bool{}
	for _, a := range in.Apps {
		if !a.valid(ids, keys) {
			return false
		}
		keys[a.Key] = true
	}
	return true
}

// valid verifica i limiti dell'applicazione, che non ripeta una chiave già vista e che citi solo estratti esistenti.
func (a BriefApp) valid(ids map[int]bool, keys map[string]bool) bool {
	if a.Key == "" || keys[a.Key] || len(a.Key) > 64 || len(a.Code) > 128 || len(a.Via) > 64 || len(a.Match) > 10 || utf8.RuneCountInString(a.Name) > 500 || utf8.RuneCountInString(a.About) > 180 || len(a.Refs) < 1 || len(a.Refs) > 6 {
		return false
	}
	for _, id := range a.Refs {
		if !ids[id] {
			return false
		}
	}
	return true
}

// Brief propone titolo, requisiti, domande aperte e impatti sugli applicativi a partire dagli estratti ricevuti. Serve portal.submit o element.write, e anche element.read con element.write se ci sono applicativi; l'organizzazione deve essere quella dell'input. Restituisce la risposta del modello e l'uso (token, ms, dollari); ErrForbidden se manca un permesso.
func (s *Service) Brief(ctx context.Context, tenant string, actor engine.Actor, in BriefInput) (*BriefResult, error) {
	return s.BriefProgress(ctx, tenant, actor, in, nil)
}

// BriefProgress comunica solo le fasi di elaborazione. Il testo del modello resta riservato fino alla validazione.
func (s *Service) BriefProgress(ctx context.Context, tenant string, actor engine.Actor, in BriefInput, progress func(string)) (*BriefResult, error) {
	if !canBrief(actor, tenant, in) {
		return nil, ErrForbidden
	}
	if !in.valid() {
		return nil, invalid("sources", "ai.brief_invalid", "Estratti o riferimenti non validi.")
	}
	var target *Target
	var mask *masking.Masker
	var reasons []string
	err := s.o.DB.InTenant(ctx, tenant, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		feature := FeatureDrafts
		if len(in.Apps) > 0 {
			if _, _, err = s.Resolve(ctx, tx, FeatureDrafts); err != nil {
				return err
			}
			feature = FeatureImpacts
		}
		if target, mask, err = s.cardTarget(ctx, tx, feature); err != nil {
			return err
		}
		drivers, err := demand.ListDrivers(ctx, tx)
		for _, d := range drivers.Active() {
			reasons = append(reasons, d.Key)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	for i, s := range in.Sources {
		in.Sources[i].Text = mask.Mask(s.Text)
	}
	for i, a := range in.Apps {
		in.Apps[i].Name = mask.Mask(a.Name)
		in.Apps[i].About = mask.Mask(a.About)
		in.Apps[i].Code = mask.Mask(a.Code)
	}
	data, err := json.Marshal(briefRequest{Apps: in.Apps, Sources: in.Sources})
	if err != nil {
		return nil, err
	}
	if progress != nil {
		progress("generating")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	start := time.Now()
	resp, err := s.Call(ctx, target, Request{Brief: target.TierEffort == "", System: strings.Replace(briefPrompt, "{drivers}", strings.Join(reasons, ", "), 1), Messages: []Message{{Role: RoleUser, Text: string(data)}}, MaxTokens: 3400}, CallMeta{TenantID: tenant, Actor: actor})
	if err != nil {
		return nil, err
	}
	if progress != nil {
		progress("validating")
	}
	// La risposta del modello è JSON libero: resta una mappa.
	var answer map[string]any
	if resp.Stop == StopRefusal || parseJSONObject(resp.Message.Text, &answer) != nil || answer["title"] == nil {
		return nil, &Error{Status: 502, Code: "ai.brief_incomplete", Msg: "Proposta incompleta. Riduci il testo e riprova."}
	}
	return &BriefResult{Answer: answer, Usage: briefUsage{Input: resp.InputTokens, Ms: time.Since(start).Milliseconds(), Output: resp.OutputTokens,
		USD: CostCached(target.Provider, target.Model, resp.InputTokens, resp.CacheReadTokens, resp.CacheWriteTokens, resp.OutputTokens)}}, nil
}

// canBrief dice se la persona può chiedere la proposta: serve poter inviare, e per le applicazioni anche leggere e scrivere.
func canBrief(actor engine.Actor, tenant string, in BriefInput) bool {
	if actor.MemberID == "" || tenant != in.Tenant || !(actor.Has("portal.submit") || actor.Has("element.write")) {
		return false
	}
	if len(in.Apps) > 0 && !(actor.Has("element.read") && actor.Has("element.write")) {
		return false
	}
	return true
}

// briefRequest è il testo mandato al modello. I campi stanno in ordine alfabetico delle chiavi,
// come le serializzava la mappa di prima: il testo del messaggio non deve cambiare.
type briefRequest struct {
	Apps    []BriefApp    `json:"apps"`
	Sources []BriefSource `json:"sources"`
}

// BriefResult raccoglie la proposta del modello in formato libero e i consumi misurati dal servizio.
type BriefResult struct {
	Answer map[string]any `json:"answer"`
	Usage  briefUsage     `json:"usage"`
}

type briefUsage struct {
	Input  int64   `json:"input"`
	Ms     int64   `json:"ms"`
	Output int64   `json:"output"`
	USD    float64 `json:"usd"`
}
