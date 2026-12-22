package evidence

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Collegamento di un'evidenza già esistente a un altro controllo (le proposte
// dell'assistente accettate dalla persona; vale anche a mano). Chi può: grc.admin, oppure il
// responsabile del controllo a cui si collega, come per la creazione di un'evidenza. La firma
// dell'evidenza non cambia (non comprende i controlli): l'evidenza vale anche per il nuovo
// controllo, e il grado di copertura dichiarato resta come informazione per chi verifica.

// LinkInput collega un'evidenza a un controllo.
type LinkInput struct {
	Evidence string `json:"evidence"`
	Control  string `json:"control"`
	// Coverage: full | partial (vuoto = non dichiarata).
	Coverage string `json:"coverage"`
	Note     string `json:"note"`
	// Via: manual | ai (proposta dell'assistente accettata dalla persona).
	Via string `json:"via"`
}

// LinkResult è l'esito del collegamento.
type LinkResult struct {
	EvidenceKey string `json:"evidence"`
	ControlKey  string `json:"control"`
	// Already: il collegamento c'era già (il grado e la nota si aggiornano).
	Already bool `json:"already"`
}

// LinkEvidence collega un'evidenza esistente a un controllo.
func (s *Service) LinkEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, in LinkInput) (*LinkResult, error) {
	evID, err := s.evidenceID(ctx, tx, strings.TrimSpace(in.Evidence))
	if err != nil {
		return nil, engine.NotFound("evidence", "evidence", "evidenza %q inesistente", in.Evidence)
	}
	ctrlID, err := s.ControlRef(ctx, tx, strings.TrimSpace(in.Control))
	if err != nil {
		return nil, engine.NotFound("control", "control", "controllo %q inesistente", in.Control)
	}
	if !actor.Has(core.PermAdmin) {
		ok, err := isOwnerOf(ctx, tx, actor, []string{ctrlID})
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrForbidden
		}
	}
	if err := normalizeLinkInput(&in); err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	status, err := q.EvidenceStatus(ctx, evID)
	if err != nil {
		return nil, err
	}
	if status == "rejected" || status == "revoked" {
		return nil, engine.InvalidCode("validation.grc.evidence_not_linkable", "evidence", "un'evidenza respinta o revocata non si collega")
	}
	existed, err := q.EvidenceControlLinkExists(ctx, grcsql.EvidenceControlLinkExistsParams{EvidenceID: evID, ControlID: ctrlID})
	if err != nil {
		return nil, err
	}
	if err := q.UpsertEvidenceControlLink(ctx, grcsql.UpsertEvidenceControlLinkParams{EvidenceID: evID, ControlID: ctrlID,
		Coverage: sqlval.OptionalString(in.Coverage), Note: sqlval.OptionalString(in.Note), Via: in.Via,
		LinkedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	out := &LinkResult{Already: existed}
	refs, err := q.EvidenceControlRefs(ctx, grcsql.EvidenceControlRefsParams{EvidenceID: evID, ControlID: ctrlID})
	if err != nil {
		return nil, err
	}
	if refs.EvidenceRef == nil || refs.ControlRef == nil {
		return nil, errors.New("riferimento dell'evidenza o del controllo mancante")
	}
	out.EvidenceKey, out.ControlKey = *refs.EvidenceRef, *refs.ControlRef
	if err := engine.AddActivity(ctx, tx, evID, actor.MemberID, "grc", "linked", map[string]any{"control": out.ControlKey, "coverage": in.Coverage, "via": in.Via}, nil); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "grc.evidence.link", core.EvidenceType, evID, map[string]any{"control": ctrlID, "coverage": in.Coverage,
		"via": in.Via, "already": existed}); err != nil {
		return nil, err
	}
	return out, nil
}

// normalizeLinkInput controlla grado, origine e nota di un collegamento e porta a "manual" l'origine vuota.
func normalizeLinkInput(in *LinkInput) error {
	switch in.Coverage {
	case "", "full", "partial":
	default:
		return engine.InvalidValue("coverage", "copertura non ammessa (full, partial)")
	}
	if in.Via == "" {
		in.Via = "manual"
	}
	if in.Via != "manual" && in.Via != "ai" {
		return engine.InvalidValue("via", "origine non ammessa (manual, ai)")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 2000 {
		return engine.TooLong("note", 2000, "nota troppo lunga (massimo 2000 caratteri)")
	}
	return nil
}

// LinkCoverage è il grado dichiarato di un collegamento evidenza → controllo.
type LinkCoverage struct {
	Coverage string `json:"coverage,omitempty"`
	Note     string `json:"note,omitempty"`
	Via      string `json:"via"`
}

// CanLink dice se l'attore può collegare evidenze a quel controllo (grc.admin o responsabile).
func (s *Service) CanLink(ctx context.Context, tx pgx.Tx, actor engine.Actor, controlID string) (bool, error) {
	if actor.Has(core.PermAdmin) {
		return true, nil
	}
	return isOwnerOf(ctx, tx, actor, []string{controlID})
}
