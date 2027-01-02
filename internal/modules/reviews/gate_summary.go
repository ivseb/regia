package reviews

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

func init() {
	i18n.RegisterPhrases([][2]string{
		{"Manca 1 valutazione obbligatoria", "1 mandatory review is missing"},
		{"Mancano {n} valutazioni obbligatorie", "{n} mandatory reviews are missing"},
		{"1 valutazione con esito non favorevole", "1 review with an unfavourable outcome"},
		{"{n} valutazioni con esito non favorevole", "{n} reviews with an unfavourable outcome"},
	})
}

// gateHead dice cosa manca al cancello delle valutazioni, in una frase: «Mancano 3 valutazioni obbligatorie»,
// «1 valutazione con esito non favorevole», o le due frasi di seguito (le voci seguono, ciascuna con chi deve agire).
func gateHead(open, negative int) string {
	var parts []string
	switch {
	case open == 1:
		parts = append(parts, "Manca 1 valutazione obbligatoria")
	case open > 1:
		parts = append(parts, "Mancano "+strconv.Itoa(open)+" valutazioni obbligatorie")
	}
	switch {
	case negative == 1:
		parts = append(parts, "1 valutazione con esito non favorevole")
	case negative > 1:
		parts = append(parts, strconv.Itoa(negative)+" valutazioni con esito non favorevole")
	}
	return strings.Join(parts, ". ")
}

// Chi agisce su una valutazione, e l'amministratore che lo fa d'ufficio (engine.ActsAsAdmin).
//
// Il team valutatore e chi avvia il questionario restano i titolari: la scheda dice a chi non può agire
// chi deve farlo («la compila Paolo Riva», «la esamina il team Sicurezza: Giulia Sala»), e all'amministratore
// che agisce al loro posto. Le azioni dell'amministratore che non gli spettano per ruolo si registrano con
// engine.RecordByAdmin: la compilazione una volta sola (i salvataggi sono automatici), l'esito con la
// motivazione obbligatoria, e chi avrebbe dovuto agire riceve l'avviso.

// actors descrive chi agisce sulla valutazione nello stadio attuale.
type actors struct {
	Who     string   // in parole, per la scheda e per «al posto di …»
	Members []string // le persone, per l'avviso
}

// teamActors: il team valutatore (o il solo responsabile, se decide lui).
func (s *Service) teamActors(ctx context.Context, tx pgx.Tx, r *reviewRow) (actors, error) {
	var a actors
	if r.UnitID == "" {
		a.Who = r.Team + " (nessuna unità dà ancora questo parere)"
		return a, nil
	}
	var lead string
	if r.LeadID != nil {
		name, err := reviewsql.New(tx).MemberDisplayName(ctx, *r.LeadID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return a, err
		}
		lead = name
	}
	if r.Deciders == DecidersLead && lead != "" {
		a.Who, a.Members = "il responsabile del team "+r.Team+": "+lead, []string{*r.LeadID}
		return a, nil
	}
	people, err := reviewsql.New(tx).UnitMemberNames(ctx, r.UnitID)
	if err != nil {
		return a, err
	}
	if a.Members, err = unitMembers(ctx, tx, r.UnitID); err != nil {
		return a, err
	}
	if r.LeadID != nil {
		a.Members = append(a.Members, *r.LeadID)
		if len(people) == 0 {
			people = []string{lead}
		}
	}
	a.Who = "il team " + r.Team
	if len(people) > 0 {
		a.Who += ": " + engine.NamesShort(people)
	} else {
		a.Who += " (nessuno nel team)"
	}
	return a, nil
}

// ownerActors: chi avvia il questionario e i compilatori; senza nessuno, il team.
func (s *Service) ownerActors(ctx context.Context, tx pgx.Tx, r *reviewRow) (actors, error) {
	rows, err := reviewsql.New(tx).OwnerActors(ctx, reviewsql.OwnerActorsParams{ElementID: r.ID, Roles: []string{RoleOwner, RoleCompiler}})
	if err != nil {
		return actors{}, err
	}
	var a actors
	var names []string
	for _, m := range rows {
		a.Members, names = append(a.Members, m.ID), append(names, m.DisplayName)
	}
	if len(names) == 0 {
		return s.teamActors(ctx, tx, r)
	}
	a.Who = engine.NamesShort(names)
	return a, nil
}

// stageActors: chi agisce nello stadio della valutazione (compila o esamina).
func (s *Service) stageActors(ctx context.Context, tx pgx.Tx, r *reviewRow) (actors, error) {
	switch r.Stage {
	case StageSubmitted, StageExam:
		return s.teamActors(ctx, tx, r)
	}
	return s.ownerActors(ctx, tx, r)
}

// recordByAdmin registra un'azione d'ufficio sulla valutazione, al posto di chi agisce nello stadio
// (o del team, per l'esito e le prescrizioni).
func (s *Service) recordByAdmin(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *reviewRow, action string, team bool, reason string, need bool) error {
	var a actors
	var err error
	if team {
		a, err = s.teamActors(ctx, tx, r)
	} else {
		a, err = s.stageActors(ctx, tx, r)
	}
	if err != nil {
		return err
	}
	return engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: action, ElementID: r.ID, InPlaceOf: a.Who, Members: a.Members,
		Reason: reason, NeedReason: need, Once: !need, Extra: map[string]any{"review": r.Key, "team": r.Team}})
}

// gateItems: per un cancello sulle valutazioni non superato, le valutazioni che lo bloccano con chi deve
// agire (engine.GateItems): «VAL-8 Security review: la compila Paolo Riva», «VAL-9 Design review: la
// esamina il team Architetture: Marco Gallo». Le persone ricevono l'avviso se chi amministra scavalca il
// cancello d'ufficio.
func (s *Service) gateItems(ctx context.Context, tx pgx.Tx, el *engine.Element, g engine.Gate) ([]engine.GateItem, error) {
	if !strings.Contains(g.Condition, "assessments") {
		return nil, nil
	}
	if !slices.Contains([]string{RequestType, ImpactType, ProjectType, WorkPackageType}, el.TypeKey) {
		return nil, nil
	}
	negative := blocksOnUnfavorable(g.Condition)
	ids, err := reviewsql.New(tx).GateReviewIDs(ctx, reviewsql.GateReviewIDsParams{Subject: el.ID, Negative: negative})
	if err != nil {
		return nil, err
	}
	var out []engine.GateItem
	nOpen, nNeg := 0, 0
	for _, id := range ids {
		it, unfavorable, skip, err := s.gateItemOf(ctx, tx, id, negative)
		if err != nil {
			return nil, err
		}
		if skip {
			continue
		}
		if unfavorable {
			nNeg++
		} else {
			nOpen++
		}
		out = append(out, it)
	}
	if len(out) > 0 {
		out[0].Head = gateHead(nOpen, nNeg)
	}
	return out, nil
}

// gateItemOf descrive una valutazione che blocca il cancello e chi deve agire; unfavorable dice se è conclusa con esito non favorevole (e non in attesa), skip se chi guarda non la vede.
func (s *Service) gateItemOf(ctx context.Context, tx pgx.Tx, id string, negative bool) (it engine.GateItem, unfavorable, skip bool, err error) {
	r, err := s.loadReview(ctx, tx, id, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return it, false, true, nil // riservata: chi guarda non la vede
	}
	if err != nil {
		return it, false, false, err
	}
	it = engine.GateItem{Key: r.Key, Title: r.TypeName, Link: "/assessments/" + r.Key}
	if d, err := s.disputeOf(ctx, tx, r); err != nil {
		return it, false, false, err
	} else if r.Stage == StageConcluded && d != nil && d.Open && !(negative && sqlval.Deref(r.OutcomePolarity) == "negative") {
		// Disaccordo sull'esito: la valutazione aspetta la decisione del livello sopra.
		a, err := s.disputeActors(ctx, tx, r)
		if err != nil {
			return it, false, false, err
		}
		it.Who = "disaccordo sull'esito: decide " + a.Who
		it.Members = a.Members
		return it, false, false, nil
	}
	if r.Stage == StageConcluded {
		lbl := ""
		if r.OutcomeLabel != nil {
			lbl = " («" + *r.OutcomeLabel + "»)"
		}
		team, err := s.teamActors(ctx, tx, r)
		if err != nil {
			return it, false, false, err
		}
		it.Who = "esito non favorevole" + lbl + ": serve una nuova valutazione o una deroga, con " + team.Who
		it.Members = team.Members
		return it, true, false, nil
	}
	a, err := s.stageActors(ctx, tx, r)
	if err != nil {
		return it, false, false, err
	}
	switch r.Stage {
	case StageSubmitted:
		it.Who = "aspetta che la prenda in carico " + a.Who
	case StageExam:
		it.Who = "la esamina " + a.Who
	case StageClarification:
		it.Who = "chiarimenti chiesti dal team " + r.Team + ": rispondono " + a.Who
	default:
		it.Who = "la compila " + a.Who
	}
	it.Members = a.Members
	return it, false, false, nil
}

// blocksOnUnfavorable dice se il cancello si ferma anche sugli esiti non favorevoli (fatti
// unfavorable_assessments, unfavorable_project_assessments…), oltre che sulle valutazioni obbligatorie aperte.
func blocksOnUnfavorable(condition string) bool {
	return strings.Contains(condition, "unfavorable_")
}
