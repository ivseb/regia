package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/platform/db"
)

// Proposte dal client MCP (ondata E): l'assistente esterno della persona (Claude Code, Claude
// Desktop, un IDE) scrive casi di test, story o impatti e li registra con gli strumenti
// proponi_casi_di_test, proponi_story e proponi_impatti del server MCP. Il lavoro lo fa il modello
// del client: Regia non chiama nessun fornitore e non spende il budget dell'organizzazione.
//
// Le proposte passano dagli stessi controlli delle funzioni «casi_test», «story» e «impatti»
// (checkTestCases, checkStories, checkImpacts: doppioni, applicazioni inesistenti o già impattate,
// criteri o passi vuoti, limiti) e finiscono nelle stesse tabelle con origin = 'mcp': la persona le
// decide nell'interfaccia come le altre e contano nella resa delle proposte, distinte per origine.
// Si aggiungono a quelle aperte (i doppioni delle proposte aperte si scartano); con «sostituisci»
// superano prima le proposte aperte dell'assistente per lo stesso elemento. Le proposte aperte
// dall'assistente per un elemento non superano il limite della funzione (6, 10 o 8).

// Origine di una proposta.
const (
	// OriginRegia: il modello configurato in Regia (le funzioni della scheda).
	OriginRegia = "regia"
	// OriginMCP: il modello del client MCP della persona.
	OriginMCP = "mcp"
)

// Motivi per cui Regia scarta una voce proposta (li legge il modello del client, per correggersi).
const (
	SkipNoTitle    = "senza titolo"
	SkipNoSteps    = "senza passi con l'azione"
	SkipNoCriteria = "senza criteri di accettazione"
	SkipDuplicate  = "doppione di un elemento esistente, di una proposta aperta o di un'altra voce"
	SkipOverLimit  = "oltre il limite delle proposte aperte"
	SkipUnknownApp = "applicazione inesistente, dismessa o non visibile"
	SkipImpacted   = "applicazione già impattata dalla richiesta"
	SkipOnlyDeps   = "solo le dipendenze come fonte"
)

// mcpMaxItems è il numero massimo di voci in una chiamata (oltre, l'input è sbagliato).
const mcpMaxItems = 30

// Skipped è una voce scartata dai controlli di Regia, con il motivo.
type Skipped struct {
	// Item è la posizione della voce nell'input (da 1).
	Item   int    `json:"item"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

// MCPSaved è una proposta registrata dal client MCP.
type MCPSaved struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// MCPProposals è l'esito di una chiamata proponi_* del client MCP.
type MCPProposals struct {
	Feature   string     `json:"feature"`
	Element   string     `json:"element"`
	ElementID string     `json:"element_id"`
	Saved     []MCPSaved `json:"saved"`
	Skipped   []Skipped  `json:"skipped"`
	// Replaced: proposte aperte dell'assistente superate con «sostituisci».
	Replaced int64 `json:"replaced"`
	// Open: proposte aperte dall'assistente per l'elemento dopo la chiamata.
	Open int `json:"open"`
	// Limit: quante proposte aperte dall'assistente può avere l'elemento.
	Limit int `json:"limit"`
	// ElementIDs: gli elementi letti, per il registro.
	ElementIDs []string `json:"-"`
}

func mcpItems[T any](items json.RawMessage, what string, out *[]T) error {
	if len(items) == 0 || string(items) == "null" {
		return &tools.InputError{Msg: "serve l'elenco «" + what + "» con almeno una voce"}
	}
	if err := json.Unmarshal(items, out); err != nil {
		return &tools.InputError{Msg: fmt.Sprintf("«%s» va dato come elenco di oggetti: %v", what, err)}
	}
	if len(*out) == 0 {
		return &tools.InputError{Msg: "serve l'elenco «" + what + "» con almeno una voce"}
	}
	if len(*out) > mcpMaxItems {
		return &tools.InputError{Msg: fmt.Sprintf("al massimo %d voci per chiamata in «%s»", mcpMaxItems, what)}
	}
	return nil
}

// supersedeMCP supera le proposte aperte dell'assistente della persona per l'elemento.
func supersedeMCP(ctx context.Context, tx pgx.Tx, table, column, elementID, memberID string) (int64, error) {
	tag, err := tx.Exec(ctx, `update `+table+` set status = 'superseded', decided_at = now()
		where `+column+` = $1 and created_by = $2 and status = 'proposed' and origin = '`+OriginMCP+`'`, elementID, memberID)
	return tag.RowsAffected(), err
}

func (s *Service) mcpReady(actor engine.Actor) error {
	if actor.MemberID == "" || s.o.Tools == nil || s.o.Tools.Engine == nil {
		return ErrForbidden
	}
	return nil
}

// ProposeTestCasesMCP registra i casi di test scritti dal client MCP per una story. I permessi
// (scrivere i casi, modulo «testing» acceso) li controlla chi chiama, come l'API.
func (s *Service) ProposeTestCasesMCP(ctx context.Context, tenantID string, actor engine.Actor, ref string, items json.RawMessage, replace bool) (*MCPProposals, error) {
	if err := s.mcpReady(actor); err != nil {
		return nil, err
	}
	var raw []tcRaw
	if err := mcpItems(items, "casi", &raw); err != nil {
		return nil, err
	}
	out := &MCPProposals{Feature: FeatureTestCases, Saved: []MCPSaved{}, Skipped: []Skipped{}, Limit: tcMaxProposals}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{Member: actor.MemberID}, func(tx pgx.Tx) error {
		story, err := s.storyFor(ctx, tx, actor, ref)
		if err != nil {
			return err
		}
		out.Element, out.ElementID = story.Key, story.ID
		_, existing, ids, err := s.storyLinks(ctx, tx, actor, story)
		if err != nil {
			return err
		}
		out.ElementIDs = append([]string{story.ID}, ids...)
		if replace {
			if out.Replaced, err = supersedeMCP(ctx, tx, "test_case_ai_proposals", "story_id", story.ID, actor.MemberID); err != nil {
				return err
			}
		}
		open, err := s.testCaseProposals(ctx, tx, `story_id = $1 and created_by = $2 and status = 'proposed'`, story.ID, actor.MemberID)
		if err != nil {
			return err
		}
		seen := make([]string, 0, len(existing)+len(open))
		for _, c := range existing {
			seen = append(seen, c.title)
		}
		mine := 0
		for _, p := range open {
			seen = append(seen, p.Title)
			if p.Origin == OriginMCP {
				mine++
			}
		}
		props, skipped := checkTestCases(raw, seen, nil, max(tcMaxProposals-mine, 0))
		out.Skipped = append(out.Skipped, skipped...)
		for i := range props {
			p := &props[i]
			p.Origin = OriginMCP
			if err := insertTestCaseProposal(ctx, tx, story.ID, len(open)+i, p, actor.MemberID); err != nil {
				return err
			}
			out.Saved = append(out.Saved, MCPSaved{ID: p.ID, Title: p.Title})
		}
		out.Open = mine + len(props)
		return nil
	})
	return out, err
}

// ProposeStoriesMCP registra le story scritte dal client MCP per un epic. I permessi (creare
// elementi di lavoro, modulo «work» acceso) li controlla chi chiama, come l'API.
func (s *Service) ProposeStoriesMCP(ctx context.Context, tenantID string, actor engine.Actor, ref string, items json.RawMessage, replace bool) (*MCPProposals, error) {
	if err := s.mcpReady(actor); err != nil {
		return nil, err
	}
	var raw []stRaw
	if err := mcpItems(items, "story", &raw); err != nil {
		return nil, err
	}
	out := &MCPProposals{Feature: FeatureStories, Saved: []MCPSaved{}, Skipped: []Skipped{}, Limit: stMaxProposals}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{Member: actor.MemberID}, func(tx pgx.Tx) error {
		epic, err := s.epicFor(ctx, tx, actor, ref)
		if err != nil {
			return err
		}
		out.Element, out.ElementID = epic.Key, epic.ID
		_, points, err := storyFields(ctx, tx)
		if err != nil {
			return err
		}
		// Le stesse fonti della funzione «story» (senza mascheramento: niente va a un modello di
		// Regia); servono i titoli delle story esistenti, per i doppioni.
		_, existing, ids, err := s.storiesContext(ctx, tx, actor, epic, &StoriesRead{}, nil)
		if err != nil {
			return err
		}
		out.ElementIDs = ids
		if replace {
			if out.Replaced, err = supersedeMCP(ctx, tx, "story_ai_proposals", "epic_id", epic.ID, actor.MemberID); err != nil {
				return err
			}
		}
		open, err := s.storyProposals(ctx, tx, `epic_id = $1 and created_by = $2 and status = 'proposed'`, epic.ID, actor.MemberID)
		if err != nil {
			return err
		}
		mine := 0
		for _, p := range open {
			existing = append(existing, p.Title)
			if p.Origin == OriginMCP {
				mine++
			}
		}
		props, skipped := checkStories(raw, existing, nil, points, max(stMaxProposals-mine, 0))
		out.Skipped = append(out.Skipped, skipped...)
		for i := range props {
			p := &props[i]
			p.Origin = OriginMCP
			if err := insertStoryProposal(ctx, tx, epic.ID, len(open)+i, p, actor.MemberID); err != nil {
				return err
			}
			out.Saved = append(out.Saved, MCPSaved{ID: p.ID, Title: p.Title})
		}
		out.Open = mine + len(props)
		return nil
	})
	return out, err
}

// ProposeImpactsMCP registra le applicazioni impattate scritte dal client MCP per una richiesta.
// I permessi (creare gli impatti della richiesta, demand e architettura accesi) li controlla chi
// chiama, come l'API. Regia verifica le fonti e limita la confidenza come per la funzione «impatti».
func (s *Service) ProposeImpactsMCP(ctx context.Context, tenantID string, actor engine.Actor, ref string, items json.RawMessage, replace bool) (*MCPProposals, error) {
	if err := s.mcpReady(actor); err != nil {
		return nil, err
	}
	if s.o.Tools.Arch == nil {
		return nil, ErrForbidden
	}
	var raw []impRaw
	if err := mcpItems(items, "impatti", &raw); err != nil {
		return nil, err
	}
	out := &MCPProposals{Feature: FeatureImpacts, Saved: []MCPSaved{}, Skipped: []Skipped{}, Limit: impMaxProposals}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{Member: actor.MemberID}, func(tx pgx.Tx) error {
		o := &impOutcome{}
		var err error
		if o.request, err = s.requestFor(ctx, tx, actor, ref); err != nil {
			return err
		}
		out.Element, out.ElementID = o.request.Key, o.request.ID
		// Gli stessi fatti della funzione «impatti»: catalogo visibile alla persona, applicazioni già
		// impattate, asset citati, richieste simili e dipendenze (per verificare le fonti).
		_, facts, ids, err := s.impactsContext(ctx, tx, actor, o, false, nil)
		if err != nil {
			return err
		}
		out.ElementIDs = ids
		if replace {
			if out.Replaced, err = supersedeMCP(ctx, tx, "impact_ai_proposals", "request_id", o.request.ID, actor.MemberID); err != nil {
				return err
			}
		}
		// Anche quelle dell'analisi all'invio: un'applicazione già proposta non si ripropone.
		open, err := s.impactProposals(ctx, tx, `p.request_id = $1 and (p.created_by = $2 or p.at_submit) and p.status = 'proposed'`, o.request.ID, actor.MemberID)
		if err != nil {
			return err
		}
		facts.proposed = map[string]bool{}
		mine := 0
		for _, p := range open {
			facts.proposed[p.ApplicationID] = true
			if p.Origin == OriginMCP {
				mine++
			}
		}
		props, skipped := checkImpacts(raw, facts, nil, max(impMaxProposals-mine, 0))
		out.Skipped = append(out.Skipped, skipped...)
		for i := range props {
			p := &props[i]
			p.Origin = OriginMCP
			if err := insertImpactProposal(ctx, tx, o.request.ID, len(open)+i, p, actor.MemberID); err != nil {
				return err
			}
			out.Saved = append(out.Saved, MCPSaved{ID: p.ID, Title: p.ApplicationKey + " " + p.Application})
		}
		out.Open = mine + len(props)
		return nil
	})
	return out, err
}
