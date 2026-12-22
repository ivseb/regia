package access

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

func checkDay(field string, v string) (*string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	if _, err := time.Parse(time.DateOnly, v); err != nil {
		return nil, invalid("validation.access.bad_date", field, "data non valida (AAAA-MM-GG)")
	}
	return &v, nil
}

// apply copia in c i campi dell'input, con i controlli.
func (s *Service) applyInput(ctx context.Context, tx pgx.Tx, c *Campaign, in CampaignInput, draft bool) error {
	if err := s.applyTexts(c, in); err != nil {
		return err
	}
	if err := applyLimits(c, in); err != nil {
		return err
	}
	if !draft && (in.Scope != nil || in.Reviewers != nil || in.DefaultReviewerID != nil) {
		return invalid("validation.access.launched", "scope", "perimetro e revisori si scelgono prima del lancio: dopo si riassegnano le voci")
	}
	if err := applyReviewers(ctx, tx, c, in); err != nil {
		return err
	}
	if in.Scope != nil {
		return applyScope(ctx, tx, c, *in.Scope)
	}
	return nil
}

// applyTexts copia titolo, descrizione e scadenza.
func (s *Service) applyTexts(c *Campaign, in CampaignInput) error {
	if in.Title != nil {
		t := strings.Join(strings.Fields(*in.Title), " ")
		if t == "" || len([]rune(t)) > 200 {
			return invalid("validation.access.title", "title", "serve un titolo (massimo 200 caratteri)")
		}
		c.Title = t
	}
	if in.Description != nil {
		if len(*in.Description) > 4000 {
			return engine.TooLong("description", 4000, "descrizione troppo lunga")
		}
		c.Description = strings.TrimSpace(*in.Description)
	}
	if in.DueOn != nil {
		d, err := checkDay("due_on", *in.DueOn)
		if err != nil {
			return err
		}
		if d != nil && *d < s.Now().Format(time.DateOnly) {
			return invalid("validation.access.due_past", "due_on", "la scadenza deve essere oggi o nel futuro")
		}
		c.DueOn = d
	}
	return nil
}

// applyLimits copia promemoria, esito delle voci non decise e validità dell'evidenza, entro i loro limiti.
func applyLimits(c *Campaign, in CampaignInput) error {
	if in.ReminderDays != nil {
		if *in.ReminderDays < 1 || *in.ReminderDays > 60 {
			return invalid("validation.access.reminder_days", "reminder_days", "promemoria ogni 1-60 giorni")
		}
		c.ReminderDays = *in.ReminderDays
	}
	if in.Undecided != nil {
		if *in.Undecided != "keep" && *in.Undecided != "revoke" {
			return invalid("validation.access.undecided", "undecided", "alla chiusura le voci non decise si mantengono (keep) o si revocano (revoke)")
		}
		c.Undecided = *in.Undecided
	}
	if in.EvidenceValidDays != nil {
		if *in.EvidenceValidDays < 1 || *in.EvidenceValidDays > 1095 {
			return invalid("validation.access.evidence_days", "evidence_valid_days", "validità dell'evidenza fra 1 e 1095 giorni")
		}
		c.EvidenceValidDays = *in.EvidenceValidDays
	}
	return nil
}

// applyReviewers copia il revisore predefinito e quelli per gruppo, ruolo, applicazione o esterni; devono essere membri attivi.
func applyReviewers(ctx context.Context, tx pgx.Tx, c *Campaign, in CampaignInput) error {
	if in.DefaultReviewerID != nil {
		id := strings.TrimSpace(*in.DefaultReviewerID)
		if id == "" {
			c.DefaultReviewer = nil
		} else {
			if err := activeMember(ctx, tx, id, "default_reviewer_id"); err != nil {
				return err
			}
			c.DefaultReviewer = &Person{ID: id}
		}
	}
	if in.Reviewers != nil {
		out := map[string]string{}
		for k, v := range in.Reviewers {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			kind, id, _ := strings.Cut(k, ":")
			switch {
			case k == PartExternals:
			case (kind == "group" || kind == "role" || kind == "app") && validID(id):
			default:
				return invalid("validation.access.reviewer_key", "reviewers", "revisore per gruppo, ruolo, applicazione o esterni")
			}
			if err := activeMember(ctx, tx, v, "reviewers"); err != nil {
				return err
			}
			out[k] = v
		}
		c.Reviewers = out
	}
	return nil
}

// applyScope copia il perimetro: per le campagne di Regia parti, ruoli e gruppi; per le altre le applicazioni, risolte.
func applyScope(ctx context.Context, tx pgx.Tx, c *Campaign, sc Scope) error {
	normScope(&sc)
	if c.Kind == KindRegia {
		if err := regiaScope(&sc); err != nil {
			return err
		}
	} else if err := appScope(ctx, tx, &sc); err != nil {
		return err
	}
	if len(sc.Controls) > 50 {
		return invalid("validation.access.controls", "scope", "al massimo 50 controlli")
	}
	c.Scope = sc
	return nil
}

// regiaScope controlla il perimetro di una campagna sui dati di Regia.
func regiaScope(sc *Scope) error {
	sc.Applications = []string{}
	for _, p := range sc.Parts {
		if p != PartRoles && p != PartGroups && p != PartGroupRoles && p != PartExternals && p != PartUnitAssignments {
			return invalid("validation.access.part", "scope", "parte non valida")
		}
	}
	for _, list := range [][]string{sc.Roles, sc.Groups} {
		for _, id := range list {
			if !validID(id) {
				return invalid("validation.access.scope_id", "scope", "ruolo o gruppo inesistente")
			}
		}
	}
	return nil
}

// appScope risolve le applicazioni del perimetro di una campagna su applicazioni.
func appScope(ctx context.Context, tx pgx.Tx, sc *Scope) error {
	sc.Parts, sc.Roles, sc.Groups = []string{}, []string{}, []string{}
	apps := []string{}
	for _, ref := range sc.Applications {
		app, err := resolveApp(ctx, tx, ref)
		if err != nil {
			return err
		}
		apps = append(apps, app.ID)
	}
	sc.Applications = dedupe(apps)
	return nil
}

func dedupe(v []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range v {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
