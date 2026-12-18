package grc

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	if _, err := tx.Exec(ctx, "select 1 from ext_evidence where element_id = $1 for update", id); err != nil {
		return nil, err
	}
	_, r, err := loadSig(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	expired := r.status == "valid" && r.validUntil != nil && !r.validUntil.After(now)
	switch {
	case r.source != "manual":
		return nil, engine.InvalidCode("validation.grc.evidence_auto_locked", "status", "un'evidenza automatica non si modifica: la rifà il collettore")
	case r.status == "valid" && !expired:
		return nil, engine.InvalidCode("validation.grc.evidence_signed_locked", "status", "l'evidenza è già approvata e firmata: revocala e ne fai una nuova")
	case r.status != "draft" && !expired:
		return nil, engine.InvalidCode("validation.grc.evidence_closed_locked", "status", "un'evidenza respinta o revocata non si modifica: caricane una nuova")
	}
	// Controlli collegati: quelli di ora e quelli nuovi, se cambiano.
	rows, err := tx.Query(ctx, `select control_element_id::text from grc_evidence_controls where evidence_element_id = $1`, id)
	if err != nil {
		return nil, err
	}
	current, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	ids := current
	if in.Controls != nil {
		if len(*in.Controls) == 0 {
			return nil, engine.Required("controls", "indica almeno un controllo")
		}
		ids = []string{}
		for _, k := range *in.Controls {
			cid, err := s.controlRef(ctx, tx, k)
			if err != nil {
				return nil, engine.NotFound("controls", "control", "controllo %q inesistente", k)
			}
			if !slices.Contains(ids, cid) {
				ids = append(ids, cid)
			}
		}
	}
	if !actor.Has(PermAdmin) {
		ok, err := isOwnerOf(ctx, tx, actor, current)
		if err != nil {
			return nil, err
		}
		if ok {
			ok, err = isOwnerOf(ctx, tx, actor, ids)
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.ErrForbidden
		}
	}
	changed := []string{}
	// Titolo e testo stanno sull'elemento.
	if in.Title != nil || in.Note != nil {
		if in.Title != nil && strings.TrimSpace(*in.Title) == "" {
			return nil, engine.Required("title", "il titolo non può essere vuoto")
		}
		if in.Note != nil && len(*in.Note) > 20000 {
			return nil, engine.InvalidCode("validation.note_too_long", "note", "nota troppo lunga")
		}
		if in.Note != nil && r.kind == "note" && strings.TrimSpace(*in.Note) == "" {
			return nil, engine.Required("note", "scrivi la nota")
		}
		el, err := s.eng.Get(ctx, tx, actor, id)
		if err != nil {
			return nil, err
		}
		up := engine.UpdateInput{Version: el.Version}
		if in.Title != nil && strings.TrimSpace(*in.Title) != r.title {
			t := strings.TrimSpace(*in.Title)
			up.Title = &t
			changed = append(changed, "title")
		}
		if in.Note != nil && strings.TrimSpace(*in.Note) != r.body {
			n := strings.TrimSpace(*in.Note)
			up.BodyText = &n
			changed = append(changed, "note")
		}
		if up.Title != nil || up.BodyText != nil {
			if _, err := s.eng.Update(ctx, tx, actor, id, up); err != nil {
				return nil, err
			}
		}
	}
	// Collegamento: indirizzo (link) o pagina Knowledge, secondo il tipo.
	url, page := r.url, r.page
	if in.URL != nil {
		u := strings.TrimSpace(*in.URL)
		if u == "" && r.kind == "link" {
			return nil, engine.InvalidCode("validation.grc.link_needs_url", "url", "per un link serve l'indirizzo")
		}
		if u != "" {
			if err := checkURL(u); err != nil {
				return nil, err
			}
		}
		if u != r.url {
			url = u
			changed = append(changed, "url")
		}
	}
	if in.Page != nil && r.kind == "knowledge_page" {
		if strings.TrimSpace(*in.Page) == "" {
			return nil, engine.Required("page", "indica la pagina")
		}
		pg, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(*in.Page))
		if err != nil {
			return nil, engine.NotFound("page", "page", "pagina %q inesistente", *in.Page)
		}
		if pg.ID != r.page {
			page = pg.ID
			changed = append(changed, "page")
		}
	}
	// Perimetro.
	scopeKind, target := r.scopeKind, r.target
	if in.Scope != nil {
		tg := ""
		if in.Target != nil {
			tg = *in.Target
		}
		sc, err := s.resolveScope(ctx, tx, *in.Scope, tg)
		if err != nil {
			return nil, err
		}
		if sc.Kind != scopeKind || sc.ID != target {
			scopeKind, target = sc.Kind, sc.ID
			changed = append(changed, "scope")
		}
	}
	// Validità.
	validFrom, validUntil := r.validFrom, r.validUntil
	if in.ValidFrom != nil {
		from, err := parseDay("valid_from", *in.ValidFrom)
		if err != nil {
			return nil, err
		}
		if from != nil && !from.Equal(validFrom) {
			validFrom = *from
			changed = append(changed, "valid_from")
		}
	}
	if in.ValidUntil != nil {
		until, err := parseDay("valid_until", *in.ValidUntil)
		if err != nil {
			return nil, err
		}
		if (until == nil) != (validUntil == nil) || (until != nil && !until.Equal(*validUntil)) {
			validUntil = until
			changed = append(changed, "valid_until")
		}
	}
	if validUntil != nil && !validUntil.After(validFrom) {
		return nil, engine.InvalidCode("validation.grc.valid_until_before_start", "valid_until", "la scadenza deve venire dopo l'inizio della validità")
	}
	// Un'evidenza scaduta che si corregge, se non si indica una scadenza nuova, non ne ha più: la fissa chi la rivalida.
	if expired && in.ValidUntil == nil {
		validUntil = nil
	}
	if !slices.Equal(sortedCopy(ids), sortedCopy(current)) {
		changed = append(changed, "controls")
	}
	if len(changed) == 0 && !expired {
		return nil, engine.InvalidCode("validation.grc.evidence_nothing", "title", "non è cambiato niente")
	}
	el2, ou := scopeTargetsOf(scopeKind, target)
	if _, err := tx.Exec(ctx, `update ext_evidence set url = $2, page_element_id = nullif($3, '')::uuid, scope_kind = $4, target_element_id = $5,
		target_org_unit_id = $6, valid_from = $7, valid_until = $8 where element_id = $1`,
		id, sqlval.Nullable(url), page, scopeKind, el2, ou, validFrom, validUntil); err != nil {
		return nil, err
	}
	if in.Controls != nil {
		if _, err := tx.Exec(ctx, `delete from grc_evidence_controls where evidence_element_id = $1 and not (control_element_id::text = any($2))`, id, ids); err != nil {
			return nil, err
		}
		if err := linkControls(ctx, tx, id, ids); err != nil {
			return nil, err
		}
	}
	if expired {
		// Torna bozza: la firma di prima non copre più il contenuto, serve una nuova validazione.
		if _, err := tx.Exec(ctx, `update ext_evidence set status = 'draft', signature = null, validated_by = null, validated_at = null,
			status_note = '' where element_id = $1`, id); err != nil {
			return nil, err
		}
		changed = append(changed, "back_to_draft")
	}
	if err := engine.AddActivity(ctx, tx, id, actor.MemberID, "grc", "corrected", changed, nil); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, actor, "grc.evidence.update", EvidenceType, id, map[string]any{"fields": changed, "was_expired": expired}); err != nil {
		return nil, err
	}
	return s.Evidence(ctx, tx, actor, id)
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

func scopeTargetsOf(kind, id string) (el, ou any) {
	return scopeTargets(Scope{Kind: kind, ID: id})
}
