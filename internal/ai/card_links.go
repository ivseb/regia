package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// InsertInput è una bozza riletta dalla persona, da inserire.
type InsertInput struct {
	Element string `json:"element"`
	Draft   string `json:"draft"`
	Text    string `json:"text"`
}

// Insert inserisce una bozza che la persona ha riletto (ed eventualmente cambiato): un
// commento o la nuova descrizione. Passa dagli strumenti «comment» e «update» con i permessi
// della persona, resta come proposta applicata (feature «drafts») e nel registro come
// accepted_by_user, come le proposte dell'assistente.
func (s *Service) Insert(ctx context.Context, tenantID string, actor engine.Actor, in InsertInput) (*ProposalView, error) {
	if actor.MemberID == "" || s.o.Tools == nil {
		return nil, ErrForbidden
	}
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" {
		return nil, invalid("text", "ai.draft_empty", "la bozza è vuota")
	}
	// L'input dello strumento è l'argomento libero della chiamata: resta una mappa.
	var tool string
	var input map[string]any
	switch in.Draft {
	case DraftComment, DraftReply:
		tool, input = tools.ToolComment, map[string]any{"element": in.Element, "text": in.Text}
	case DraftDescription:
		tool, input = tools.ToolUpdate, map[string]any{"element": in.Element, "text": in.Text}
	default:
		return nil, invalid("draft", "ai.draft_invalid", "tipo di bozza sconosciuto: description, comment o reply")
	}
	return s.proposeAndApply(ctx, tenantID, actor, FeatureDrafts, tool, input)
}

// LinksInput sono i collegamenti proposti alla creazione che la persona ha accettato: gli asset
// logici che la richiesta «riguarda» (le applicazioni seguono dagli asset e dagli impatti).
type LinksInput struct {
	Element string   `json:"element"`
	Links   []string `json:"links"`
}

// LinkOutcome è l'esito di un collegamento.
type LinkOutcome struct {
	Key   string `json:"key"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// Links cita nella richiesta gli asset logici accettati alla creazione, con i permessi della
// persona (come «Cita un asset» nell'analisi: chi analizza, chi ha aperto la richiesta, il
// business owner). Ogni collegamento resta nel registro di audit e, come decisione della persona,
// nel registro delle chiamate (funzione «triage»).
func (s *Service) Links(ctx context.Context, tenantID string, actor engine.Actor, in LinksInput) ([]LinkOutcome, error) {
	if actor.MemberID == "" || s.o.Tools == nil || s.o.Tools.Arch == nil {
		return nil, ErrForbidden
	}
	if len(in.Links) == 0 || len(in.Links) > 10 {
		return nil, invalid("links", "ai.links_invalid", "da uno a dieci collegamenti")
	}
	out := []LinkOutcome{}
	for _, k := range in.Links {
		o := LinkOutcome{Key: k}
		var elID string
		err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{Member: actor.MemberID}, func(tx pgx.Tx) error {
			asset, err := s.o.Tools.Engine.Get(ctx, tx, actor, strings.TrimSpace(k))
			if err != nil {
				return err
			}
			if asset.TypeKey != "logical_asset" {
				return engine.ErrNotFound
			}
			el, err := s.o.Tools.Engine.Get(ctx, tx, actor, strings.TrimSpace(in.Element))
			if err != nil {
				return err
			}
			elID = el.ID
			if err := s.o.Tools.Arch.CiteAsset(ctx, tx, actor, el.ID, asset.ID); err != nil {
				return err
			}
			return audit.AppendPayload(ctx, tx, audit.Event{Action: "ai.triage.link", EntityType: "element", EntityID: el.ID,
				ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, triageLinkAudit{AssetID: asset.ID})
		})
		outcome := "accepted_by_user"
		switch {
		case err == nil:
			o.OK = true
		case errors.Is(err, engine.ErrNotFound):
			o.Error, outcome = "elemento inesistente o non visibile", "error"
		case errors.Is(err, engine.ErrForbidden):
			o.Error, outcome = "non puoi collegare questa richiesta", "error"
		default:
			var ve *engine.ValidationError
			if !errors.As(err, &ve) {
				return nil, err
			}
			o.Error, outcome = ve.Msg, "error"
		}
		var ids []string
		if elID != "" {
			ids = []string{elID}
		}
		s.record(ctx, tenantID, callRecord{MemberID: actor.MemberID, Feature: FeatureTriage, Kind: "regia", Model: "proposal:cite_asset",
			Outcome: outcome, ElementIDs: ids})
		out = append(out, o)
	}
	return out, nil
}

// proposeAndApply prepara la scrittura con lo strumento (controlli con i permessi della persona),
// la salva come proposta della funzione e la applica subito: il clic della persona sulla bozza
// riletta è la conferma.
func (s *Service) proposeAndApply(ctx context.Context, tenantID string, actor engine.Actor, feature, tool string, input map[string]any) (*ProposalView, error) {
	raw, _ := json.Marshal(input)
	env := tools.Env{TenantID: tenantID, Actor: actor}
	res, err := s.o.Tools.Prepare(ctx, env, tool, raw)
	if err != nil {
		var ie *tools.InputError
		if errors.As(err, &ie) {
			return nil, invalid("element", "ai.proposal_invalid", ie.Msg)
		}
		if errors.Is(err, engine.ErrForbidden) {
			return nil, ErrForbidden
		}
		return nil, err
	}
	id, err := s.saveFeatureProposal(ctx, tenantID, actor, feature, tool, res)
	if err != nil {
		return nil, err
	}
	return s.Decide(ctx, tenantID, actor, id, true)
}
