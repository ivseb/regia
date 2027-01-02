package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// «Da rivedere»

// RevisitReason è un dato cambiato dopo la conclusione che la valutazione usava.
type RevisitReason struct {
	Key      string    `json:"key"`      // il dato
	Name     string    `json:"name"`     // nome leggibile del dato
	Question string    `json:"question"` // la domanda della valutazione che lo usa
	Element  string    `json:"element"`  // chiave dell'elemento che lo porta (PRJ-5, WP-3, PAG-GW)
	Before   any       `json:"before"`   // prima, come risposta della domanda
	After    any       `json:"after"`    // dopo
	At       time.Time `json:"at"`
}

// Revisit è lo stato «da rivedere» di una valutazione conclusa.
type Revisit struct {
	At      time.Time       `json:"at"`
	Reasons []RevisitReason `json:"reasons"`
}

// onFieldsChanged segna «da rivedere» le valutazioni concluse che usavano un dato cambiato
// (aggancio engine.OnFieldsChanged). Esclusa la valutazione che ha scritto il dato; non conta
// nemmeno un cambio che porta il dato d'accordo con la risposta già data.
func (s *Service) onFieldsChanged(ctx context.Context, tx pgx.Tx, ev engine.FieldsChangedEvent) error {
	if ev.Element == nil || !slices.Contains(dossierTypes, ev.Element.TypeKey) || len(ev.Changed) == 0 {
		return nil
	}
	ids, err := reviewsql.New(tx).ConcludedForElement(ctx, ev.Element.ID)
	if err != nil || len(ids) == 0 {
		return err
	}
	fc := &fieldsChange{s: s, ev: ev, subFields: map[string]map[string]engine.FieldChoice{}}
	for _, id := range ids {
		r, err := s.loadReview(ctx, tx, id, false)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if ev.Origin == "valutazione "+r.Key {
			continue
		}
		def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
		if err != nil {
			return err
		}
		reasons, err := fc.reasonsFor(ctx, tx, r, def)
		if err != nil {
			return err
		}
		if err := s.markRevisit(ctx, tx, ev.Actor, r, reasons); err != nil {
			return err
		}
	}
	return nil
}

// fieldsChange tiene, mentre si scorrono le valutazioni, i fatti prima e dopo il cambio e i campi già letti (si leggono una volta sola).
type fieldsChange struct {
	s         *Service
	ev        engine.FieldsChangedEvent
	after     engine.Facts
	before    engine.Facts
	evFields  map[string]engine.FieldChoice
	subFields map[string]map[string]engine.FieldChoice
}

// reasonsFor elenca i dati cambiati che le domande della valutazione usavano, con la risposta di prima e di dopo.
func (fc *fieldsChange) reasonsFor(ctx context.Context, tx pgx.Tx, r *reviewRow, def *Definition) ([]RevisitReason, error) {
	var reasons []RevisitReason
	for _, sec := range def.Sections {
		for i := range sec.Questions {
			q := &sec.Questions[i]
			if q.Dossier == "" || strings.HasPrefix(q.Dossier, dossierAppPrefix) || !slices.Contains(fc.ev.Changed, q.Dossier) {
				continue
			}
			reason, ok, err := fc.reasonFor(ctx, tx, r, q)
			if err != nil {
				return nil, err
			}
			if ok {
				reasons = append(reasons, reason)
			}
		}
	}
	return reasons, nil
}

// reasonFor dice se il cambio del dato cambia davvero la risposta della domanda (non vale se l'elemento sotto ha lo stesso campo o se il dato è già d'accordo con la risposta).
func (fc *fieldsChange) reasonFor(ctx context.Context, tx pgx.Tx, r *reviewRow, q *Question) (RevisitReason, bool, error) {
	ev, s := fc.ev, fc.s
	cur, has := r.Answers[q.Key]
	if !has || cur.V == nil {
		return RevisitReason{}, false, nil
	}
	// Il dato è di questo elemento solo se l'elemento sotto non ha lo stesso campo.
	if r.ImpactID != nil && ev.Element.ID != *r.ImpactID {
		shadowed, err := fc.shadowed(ctx, tx, r, q)
		if err != nil {
			return RevisitReason{}, false, err
		}
		if shadowed {
			return RevisitReason{}, false, nil
		}
	}
	var err error
	if fc.after == nil {
		if fc.after, err = s.eng.ElementFacts(ctx, tx, ev.Element); err != nil {
			return RevisitReason{}, false, err
		}
		old := *ev.Element
		old.Fields = ev.Before
		if fc.before, err = s.eng.ElementFacts(ctx, tx, &old); err != nil {
			return RevisitReason{}, false, err
		}
	}
	fact := strings.ToLower(q.Dossier)
	was, now := q.prefill(fc.before[fact]), q.prefill(fc.after[fact])
	if jsonEqual(was, now) || (now != nil && jsonEqual(now, cur.V)) {
		return RevisitReason{}, false, nil
	}
	name := q.Dossier
	if fc.evFields == nil {
		if fc.evFields, err = s.eng.FieldChoices(ctx, tx, ev.Element.TypeKey); err != nil && !errors.Is(err, engine.ErrNotFound) {
			return RevisitReason{}, false, err
		}
	}
	if c, ok := fc.evFields[q.Dossier]; ok {
		name = c.Name
	}
	return RevisitReason{Key: q.Dossier, Name: name, Question: q.Key, Element: ev.Element.Key, Before: was, After: now, At: time.Now().UTC()}, true, nil
}

// shadowed dice se l'impatto o il work package della valutazione ha lo stesso campo, e quindi il dato cambiato non è suo.
func (fc *fieldsChange) shadowed(ctx context.Context, tx pgx.Tx, r *reviewRow, q *Question) (bool, error) {
	subType := ImpactType
	if r.OnProject {
		subType = WorkPackageType
	}
	m, ok := fc.subFields[subType]
	if !ok {
		var err error
		if m, err = fc.s.eng.FieldChoices(ctx, tx, subType); err != nil && !errors.Is(err, engine.ErrNotFound) {
			return false, err
		}
		fc.subFields[subType] = m
	}
	_, shadowed := m[q.Dossier]
	return shadowed, nil
}

// onApplicationChanged: lo stesso per i dati dell'applicazione (criticità, classificazione dei
// dati, hosting, funzione critica) letti dalle domande «application.…».
func (s *Service) onApplicationChanged(ctx context.Context, tx pgx.Tx, ev engine.ApplicationChangedEvent) error {
	ids, err := reviewsql.New(tx).ConcludedForApplication(ctx, ev.ApplicationID)
	if err != nil || len(ids) == 0 {
		return err
	}
	for _, id := range ids {
		r, err := s.loadReview(ctx, tx, id, false)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		def, _, err := loadTemplateVersion(ctx, tx, r.TemplateID)
		if err != nil {
			return err
		}
		var reasons []RevisitReason
		for _, sec := range def.Sections {
			for i := range sec.Questions {
				q := &sec.Questions[i]
				a := appDatumOf(q.Dossier)
				if a == nil || !slices.Contains(ev.Changed, a.Fact) {
					continue
				}
				cur, has := r.Answers[q.Key]
				if !has || cur.V == nil {
					continue
				}
				was, now := q.prefill(ev.Before[a.Fact]), q.prefill(ev.After[a.Fact])
				if jsonEqual(was, now) || (now != nil && jsonEqual(now, cur.V)) {
					continue
				}
				reasons = append(reasons, RevisitReason{Key: q.Dossier, Name: a.Name, Question: q.Key, Element: ev.ApplicationKey, Before: was, After: now, At: time.Now().UTC()})
			}
		}
		if err := s.markRevisit(ctx, tx, ev.Actor, r, reasons); err != nil {
			return err
		}
	}
	return nil
}

// markRevisit segna la valutazione «da rivedere» aggiungendo i motivi (un dato già segnalato tiene il
// «prima» originale). Senza motivi non fa niente.
func (s *Service) markRevisit(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, reasons []RevisitReason) error {
	if len(reasons) == 0 {
		return nil
	}
	q := reviewsql.New(tx)
	raw, err := q.LockRevisitReason(ctx, r.ID)
	if err != nil {
		return err
	}
	var cur []RevisitReason
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &cur)
	}
	for _, n := range reasons {
		merged := false
		for i := range cur {
			if cur[i].Key == n.Key && cur[i].Question == n.Question {
				cur[i].After, cur[i].At, cur[i].Element = n.After, n.At, n.Element
				merged = true
			}
		}
		if !merged {
			cur = append(cur, n)
		}
	}
	out, _ := json.Marshal(cur)
	if err := q.MarkRevisit(ctx, reviewsql.MarkRevisitParams{ElementID: r.ID, RevisitReason: out}); err != nil {
		return err
	}
	keys := make([]string, len(reasons))
	for i, x := range reasons {
		keys[i] = x.Key
	}
	// «Da rivedere» è lavoro del team, che di una valutazione chiusa da sola non aveva ancora il ruolo.
	if disputeToTeam(r) {
		if err := setUnitRole(ctx, tx, actor, r.ID, RoleTeam, r.UnitID); err != nil {
			return err
		}
	}
	payload := revisitData{Data: keys}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "review", "revisit", payload, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "review.revisit", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// revisitOf legge il «da rivedere» della valutazione (nil se non c'è).
func revisitOf(ctx context.Context, tx pgx.Tx, reviewID string) (*Revisit, error) {
	x, err := reviewsql.New(tx).RevisitOf(ctx, reviewID)
	if err != nil {
		return nil, err
	}
	if x.RevisitAt == nil {
		return nil, nil
	}
	rv := &Revisit{At: *x.RevisitAt, Reasons: []RevisitReason{}}
	if len(x.RevisitReason) > 0 {
		if err := json.Unmarshal(x.RevisitReason, &rv.Reasons); err != nil {
			return nil, err
		}
	}
	return rv, nil
}

// ClearRevisit toglie il segno «da rivedere» con una nota (obbligatoria): il dato cambiato non
// cambia la valutazione. Lo fa il team della valutazione, chi la avvia, o chi amministra
// d'ufficio con la motivazione. Per rifare la valutazione si apre una nuova dello stesso tipo.
func (s *Service) ClearRevisit(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*View, error) {
	el, r, err := s.resolve(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	p, err := s.permsOf(ctx, tx, actor, r)
	if err != nil {
		return nil, err
	}
	if !(p.team || p.lead || p.owner || p.admin) {
		return nil, engine.ErrForbidden
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, engine.Required("note", "scrivi perché la valutazione resta valida")
	}
	if len(note) > 10000 {
		return nil, engine.InvalidCode("validation.reviews.note_too_long", "note", "motivazione troppo lunga")
	}
	rv, err := revisitOf(ctx, tx, r.ID)
	if err != nil {
		return nil, err
	}
	if rv == nil {
		return nil, engine.InvalidCode("validation.reviews.revisit_none", "review", "la valutazione non è segnata da rivedere")
	}
	if !(p.team || p.lead || p.owner) {
		if err := s.recordByAdmin(ctx, tx, actor, r, "review.revisit_clear", true, note, true); err != nil {
			return nil, err
		}
	}
	if err := reviewsql.New(tx).ClearRevisit(ctx, reviewsql.ClearRevisitParams{ElementID: r.ID, ClearedBy: sqlval.OptionalString(actor.MemberID), Note: note}); err != nil {
		return nil, err
	}
	keys := make([]string, len(rv.Reasons))
	for i, x := range rv.Reasons {
		keys[i] = x.Key
	}
	cleared := revisitCleared{Note: note, Data: keys}
	if err := engine.AddActivity(ctx, tx, r.ID, actor.MemberID, "review", "revisit_cleared", cleared, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "review.revisit_clear", EntityType: TypeKey, EntityID: r.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, cleared); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// revisitFacts: valutazioni concluse segnate «da rivedere» di un progetto, un work package, una
// richiesta o un impatto.
func (s *Service) revisitFacts(ctx context.Context, tx pgx.Tx, id string, f engine.Facts) error {
	n, err := reviewsql.New(tx).RevisitCount(ctx, id)
	if err != nil {
		return err
	}
	f.Set("assessments_to_review", int(n))
	return nil
}
