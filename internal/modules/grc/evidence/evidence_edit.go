package evidence

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Correggere un'evidenza. Si cambia finché è una bozza, o scaduta (e allora torna bozza e
// va rivalidata: il contenuto firmato non si riscrive sotto la firma). Un'evidenza valida, cioè
// approvata e firmata, non si tocca: si revoca e se ne fa una nuova. Stesso permesso di chi la
// crea: grc.admin, o il responsabile di tutti i suoi controlli.

// EvidenceUpdate: i campi presenti cambiano. Controls, se presente, sostituisce i controlli collegati.
type EvidenceUpdate struct {
	Title      *string   `json:"title"`
	Note       *string   `json:"note"`
	URL        *string   `json:"url"`
	Page       *string   `json:"page"`
	Scope      *string   `json:"scope"`
	Target     *string   `json:"target"`
	ValidFrom  *string   `json:"valid_from"`
	ValidUntil *string   `json:"valid_until"`
	Controls   *[]string `json:"controls"`
}

// UpdateEvidence modifica un'evidenza manuale in bozza o scaduta.
func (s *Service) UpdateEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in EvidenceUpdate) (*EvidenceView, error) {
	id, err := s.evidenceID(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	q := grcsql.New(tx)
	if err := q.LockEvidence(ctx, id); err != nil {
		return nil, err
	}
	_, r, err := loadSig(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	expired := r.status == "valid" && r.validUntil != nil && !r.validUntil.After(s.Now())
	if err := checkEvidenceEditable(r, expired); err != nil {
		return nil, err
	}
	current, ids, err := s.evidenceControlChange(ctx, tx, actor, q, id, in)
	if err != nil {
		return nil, err
	}
	changed := []string{}
	if err := s.updateEvidenceTexts(ctx, tx, actor, id, r, in, &changed); err != nil {
		return nil, err
	}
	url, page, err := s.evidenceLinkChange(ctx, tx, actor, r, in, &changed)
	if err != nil {
		return nil, err
	}
	scopeKind, target, err := s.evidenceScopeChange(ctx, tx, r, in, &changed)
	if err != nil {
		return nil, err
	}
	validFrom, validUntil, err := evidenceValidityChange(r, in, expired, &changed)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(SortedCopy(ids), SortedCopy(current)) {
		changed = append(changed, "controls")
	}
	if len(changed) == 0 && !expired {
		return nil, engine.InvalidCode("validation.grc.evidence_nothing", "title", "non è cambiato niente")
	}
	el2, ou := scopeTargetsOf(scopeKind, target)
	if err := q.UpdateEvidenceFields(ctx, grcsql.UpdateEvidenceFieldsParams{ElementID: id, Url: sqlval.OptionalString(url), Page: page,
		ScopeKind: scopeKind, TargetElementID: el2, TargetOrgUnitID: ou, ValidFrom: validFrom, ValidUntil: validUntil}); err != nil {
		return nil, err
	}
	if err := relinkEvidenceControls(ctx, tx, q, id, in, ids); err != nil {
		return nil, err
	}
	if err := recordEvidenceUpdate(ctx, tx, q, actor, id, changed, expired); err != nil {
		return nil, err
	}
	return s.Evidence(ctx, tx, actor, id)
}

// relinkEvidenceControls sostituisce i collegamenti ai controlli solo se la modifica li indica.
func relinkEvidenceControls(ctx context.Context, tx pgx.Tx, q *grcsql.Queries, id string, in EvidenceUpdate, ids []string) error {
	if in.Controls == nil {
		return nil
	}
	if err := q.UnlinkOtherControls(ctx, grcsql.UnlinkOtherControlsParams{EvidenceID: id, Keep: ids}); err != nil {
		return err
	}
	return linkControls(ctx, tx, id, ids)
}

// recordEvidenceUpdate riporta in bozza l'evidenza scaduta e scrive la correzione nella storia e nel registro.
func recordEvidenceUpdate(ctx context.Context, tx pgx.Tx, q *grcsql.Queries, actor engine.Actor, id string, changed []string, expired bool) error {
	if expired {
		// Torna bozza: la firma di prima non copre più il contenuto, serve una nuova validazione.
		if err := q.EvidenceBackToDraft(ctx, id); err != nil {
			return err
		}
		changed = append(changed, "back_to_draft")
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "grc", "corrected", changed, nil); err != nil {
		return err
	}
	return core.Audited(ctx, tx, actor, "grc.evidence.update", core.EvidenceType, id, map[string]any{"fields": changed, "was_expired": expired})
}

// checkEvidenceEditable dice perché un'evidenza non si può correggere: automatica, firmata e ancora valida, respinta o revocata.
func checkEvidenceEditable(r *evRow, expired bool) error {
	switch {
	case r.source != "manual":
		return engine.InvalidCode("validation.grc.evidence_auto_locked", "status", "un'evidenza automatica non si modifica: la rifà il collettore")
	case r.status == "valid" && !expired:
		return engine.InvalidCode("validation.grc.evidence_signed_locked", "status", "l'evidenza è già approvata e firmata: revocala e ne fai una nuova")
	case r.status != "draft" && !expired:
		return engine.InvalidCode("validation.grc.evidence_closed_locked", "status", "un'evidenza respinta o revocata non si modifica: caricane una nuova")
	}
	return nil
}

// evidenceControlChange restituisce i controlli collegati ora e quelli voluti, e chiede che chi non amministra sia responsabile di entrambi.
func (s *Service) evidenceControlChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *grcsql.Queries, id string, in EvidenceUpdate) ([]string, []string, error) {
	current, err := q.EvidenceControlIDs(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	ids := current
	if in.Controls != nil {
		if len(*in.Controls) == 0 {
			return nil, nil, engine.Required("controls", "indica almeno un controllo")
		}
		ids = []string{}
		for _, k := range *in.Controls {
			cid, err := s.ControlRef(ctx, tx, k)
			if err != nil {
				return nil, nil, engine.NotFound("controls", "control", "controllo %q inesistente", k)
			}
			if !slices.Contains(ids, cid) {
				ids = append(ids, cid)
			}
		}
	}
	if !actor.Has(core.PermAdmin) {
		ok, err := isOwnerOf(ctx, tx, actor, current)
		if err != nil {
			return nil, nil, err
		}
		if ok {
			ok, err = isOwnerOf(ctx, tx, actor, ids)
		}
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, engine.ErrForbidden
		}
	}
	return current, ids, nil
}

// updateEvidenceTexts corregge titolo e testo, che stanno sull'elemento, e annota ciò che cambia.
func (s *Service) updateEvidenceTexts(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, r *evRow, in EvidenceUpdate, changed *[]string) error {
	if in.Title == nil && in.Note == nil {
		return nil
	}
	if in.Title != nil && strings.TrimSpace(*in.Title) == "" {
		return engine.Required("title", "il titolo non può essere vuoto")
	}
	if in.Note != nil && len(*in.Note) > 20000 {
		return engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
	}
	if in.Note != nil && r.kind == "note" && strings.TrimSpace(*in.Note) == "" {
		return engine.Required("note", "scrivi la nota")
	}
	el, err := s.Eng.Get(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	up := engine.UpdateInput{Version: el.Version}
	if in.Title != nil && strings.TrimSpace(*in.Title) != r.title {
		t := strings.TrimSpace(*in.Title)
		up.Title = &t
		*changed = append(*changed, "title")
	}
	if in.Note != nil && strings.TrimSpace(*in.Note) != r.body {
		n := strings.TrimSpace(*in.Note)
		up.BodyText = &n
		*changed = append(*changed, "note")
	}
	if up.Title != nil || up.BodyText != nil {
		if _, err := s.Eng.Update(ctx, tx, actor, id, up); err != nil {
			return err
		}
	}
	return nil
}

// evidenceLinkChange applica il nuovo indirizzo (link) o la nuova pagina Knowledge, secondo il tipo.
func (s *Service) evidenceLinkChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *evRow, in EvidenceUpdate, changed *[]string) (string, string, error) {
	url, page := r.url, r.page
	if in.URL != nil {
		u := strings.TrimSpace(*in.URL)
		if u == "" && r.kind == "link" {
			return "", "", engine.InvalidCode("validation.grc.link_needs_url", "url", "per un link serve l'indirizzo")
		}
		if u != "" {
			if err := CheckURL(u); err != nil {
				return "", "", err
			}
		}
		if u != r.url {
			url = u
			*changed = append(*changed, "url")
		}
	}
	if in.Page != nil && r.kind == "knowledge_page" {
		if strings.TrimSpace(*in.Page) == "" {
			return "", "", engine.Required("page", "indica la pagina")
		}
		pg, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(*in.Page))
		if err != nil {
			return "", "", engine.NotFound("page", "page", "pagina %q inesistente", *in.Page)
		}
		if pg.ID != r.page {
			page = pg.ID
			*changed = append(*changed, "page")
		}
	}
	return url, page, nil
}

// evidenceScopeChange applica il nuovo perimetro, se indicato, e annota se cambia.
func (s *Service) evidenceScopeChange(ctx context.Context, tx pgx.Tx, r *evRow, in EvidenceUpdate, changed *[]string) (string, string, error) {
	scopeKind, target := r.scopeKind, r.target
	if in.Scope != nil {
		tg := ""
		if in.Target != nil {
			tg = *in.Target
		}
		sc, err := s.ResolveScope(ctx, tx, *in.Scope, tg)
		if err != nil {
			return "", "", err
		}
		if sc.Kind != scopeKind || sc.ID != target {
			scopeKind, target = sc.Kind, sc.ID
			*changed = append(*changed, "scope")
		}
	}
	return scopeKind, target, nil
}

// evidenceValidityChange applica la validità nuova; un'evidenza scaduta senza scadenza nuova resta senza, la fissa chi la rivalida.
func evidenceValidityChange(r *evRow, in EvidenceUpdate, expired bool, changed *[]string) (time.Time, *time.Time, error) {
	validFrom, validUntil := r.validFrom, r.validUntil
	if in.ValidFrom != nil {
		from, err := ParseDay("valid_from", *in.ValidFrom)
		if err != nil {
			return validFrom, validUntil, err
		}
		if from != nil && !from.Equal(validFrom) {
			validFrom = *from
			*changed = append(*changed, "valid_from")
		}
	}
	if in.ValidUntil != nil {
		until, err := ParseDay("valid_until", *in.ValidUntil)
		if err != nil {
			return validFrom, validUntil, err
		}
		if (until == nil) != (validUntil == nil) || (until != nil && !until.Equal(*validUntil)) {
			validUntil = until
			*changed = append(*changed, "valid_until")
		}
	}
	if validUntil != nil && !validUntil.After(validFrom) {
		return validFrom, validUntil, engine.InvalidCode("validation.grc.valid_until_before_start", "valid_until", "la scadenza deve venire dopo l'inizio della validità")
	}
	if expired && in.ValidUntil == nil {
		validUntil = nil
	}
	return validFrom, validUntil, nil
}

// SortedCopy restituisce una copia ordinata, senza toccare l'originale.
func SortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

func scopeTargetsOf(kind, id string) (el, ou *string) {
	return coverage.ScopeTargets(coverage.Scope{Kind: kind, ID: id})
}
