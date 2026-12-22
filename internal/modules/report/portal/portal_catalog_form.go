package portal

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/modules/report/status"
)

func formLimit(code string, params map[string]any, msg string, args ...any) error {
	return engine.InvalidParams(code, "form", params, msg, args...)
}

// cleanForm controlla il modulo contro il tipo: campi esistenti e non ripetuti, condizioni valide, regole coerenti.
func (s *Service) cleanForm(ctx context.Context, tx pgx.Tx, typeKey string, in EntryForm) (EntryForm, error) {
	normalizeForm(&in)
	var err error
	if in.Intro, err = formTrim(in.Intro, 1000, "intro"); err != nil {
		return in, err
	}
	if in.TitleLabel, err = formTrim(in.TitleLabel, 120, "title_label"); err != nil {
		return in, err
	}
	if in.DescLabel, err = formTrim(in.DescLabel, 120, "desc_label"); err != nil {
		return in, err
	}
	if len(in.Steps) > maxSteps {
		return in, formLimit("validation.portal.form_too_many_steps", map[string]any{"max": maxSteps}, "al massimo %d passi", maxSteps)
	}
	fields, err := s.typeFieldKeys(ctx, tx, typeKey)
	if err != nil {
		return in, err
	}
	q := portalsql.New(tx)
	known := map[string]bool{}
	for _, f := range fields {
		known[f.Key] = true
	}
	if err := cleanFormSteps(&in, typeKey, known); err != nil {
		return in, err
	}
	if err := s.cleanSponsor(ctx, tx, &in); err != nil {
		return in, err
	}
	if len(in.Routes) > maxRoutes {
		return in, formLimit("validation.portal.route_too_many", map[string]any{"max": maxRoutes}, "al massimo %d regole", maxRoutes)
	}
	if err := cleanFormRoutes(ctx, q, &in); err != nil {
		return in, err
	}
	return in, nil
}

// formTrim pulisce un testo del modulo e rifiuta quello oltre il limite di caratteri.
func formTrim(v string, max int, what string) (string, error) {
	v = strings.TrimSpace(v)
	if len([]rune(v)) > max {
		return "", formLimit("validation.portal.form_text_limits", map[string]any{"what": what, "max": max}, "«%s»: massimo %d caratteri", what, max)
	}
	return v, nil
}

// cleanFormSteps controlla i passi del modulo: campi del tipo, mai ripetuti, testi nei limiti, condizioni valide.
func cleanFormSteps(in *EntryForm, typeKey string, known map[string]bool) error {
	var err error
	seen := map[string]bool{}
	for i := range in.Steps {
		st := &in.Steps[i]
		if st.Preset != "" && st.Preset != "context" && st.Preset != "details" {
			st.Preset = ""
		}
		if st.Title, err = formTrim(st.Title, 80, "title"); err != nil {
			return err
		}
		if st.Intro, err = formTrim(st.Intro, 1000, "intro"); err != nil {
			return err
		}
		for j := range st.Fields {
			f := &st.Fields[j]
			id := f.Key
			if f.Std {
				id = "std:" + f.Key
				if typeKey != core.RequestType || !standardKnown(f.Key) {
					return formLimit("validation.portal.form_field_unknown", map[string]any{"field": f.Key}, "il dato «%s» non è disponibile per questo tipo", f.Key)
				}
			} else if !known[f.Key] {
				return formLimit("validation.portal.form_field_unknown", map[string]any{"field": f.Key}, "il campo «%s» non è del tipo", f.Key)
			}
			if seen[id] {
				return formLimit("validation.portal.form_field_repeated", map[string]any{"field": f.Key}, "il campo «%s» è ripetuto", f.Key)
			}
			seen[id] = true
			if f.Label, err = formTrim(f.Label, 120, "label"); err != nil {
				return err
			}
			if f.Help, err = formTrim(f.Help, 300, "help"); err != nil {
				return err
			}
			if f.VisibleWhen = strings.TrimSpace(f.VisibleWhen); f.VisibleWhen != "" {
				if _, err := engine.ParseCondition(f.VisibleWhen); err != nil {
					return formLimit("validation.portal.condition_invalid", map[string]any{"field": f.Key}, "condizione del campo «%s» non valida: %v", f.Key, err)
				}
			}
		}
	}
	return nil
}

// cleanFormRoutes normalizza e controlla le regole di instradamento: condizione, priorità, ruolo e destinatario esistenti.
func cleanFormRoutes(ctx context.Context, q *portalsql.Queries, in *EntryForm) error {
	var err error
	for i := range in.Routes {
		r := &in.Routes[i]
		r.When, r.Role, r.TeamID, r.GroupID, r.Label = strings.TrimSpace(r.When), strings.TrimSpace(r.Role), strings.TrimSpace(r.TeamID), strings.TrimSpace(r.GroupID), strings.TrimSpace(r.Label)
		if _, err := engine.ParseCondition(r.When); err != nil {
			return formLimit("validation.portal.condition_invalid", map[string]any{"field": fmt.Sprint(i + 1)}, "condizione della regola %d non valida: %v", i+1, err)
		}
		if r.Priority != "" && priorityTags[r.Priority] == "" {
			return formLimit("validation.portal.route_priority_invalid", map[string]any{"rule": i + 1}, "regola %d: priorità non valida", i+1)
		}
		if len([]rune(r.Label)) > 40 {
			return formLimit("validation.portal.form_text_limits", map[string]any{"what": "label", "max": 40}, "l'etichetta iniziale ha al massimo 40 caratteri")
		}
		if (r.Role == "") != (r.TeamID == "" && r.GroupID == "") || (r.TeamID != "" && r.GroupID != "") {
			return formLimit("validation.portal.route_target_required", map[string]any{"rule": i + 1}, "regola %d: indica il ruolo e un team oppure un gruppo", i+1)
		}
		if r.Role != "" {
			ok, err := q.ObjectRoleExists(ctx, r.Role)
			if err != nil {
				return err
			}
			if !ok {
				return formLimit("validation.portal.route_role_unknown", map[string]any{"rule": i + 1}, "regola %d: il ruolo non esiste", i+1)
			}
		}
		for _, t := range []struct {
			id     string
			exists func(context.Context, string) (bool, error)
		}{{r.TeamID, q.TeamExists}, {r.GroupID, q.GroupExists}} {
			if t.id == "" {
				continue
			}
			ok := false
			if status.UuidOK(t.id) {
				if ok, err = t.exists(ctx, t.id); err != nil {
					return err
				}
			}
			if !ok {
				return formLimit("validation.portal.route_target_unknown", map[string]any{"rule": i + 1}, "regola %d: il team o il gruppo non esiste", i+1)
			}
		}
	}
	return nil
}

// cleanSponsor controlla la regola dello sponsor del modulo: la persona fissa deve esistere ed essere attiva.
func (s *Service) cleanSponsor(ctx context.Context, tx pgx.Tx, in *EntryForm) error {
	switch in.Sponsor.Mode {
	case "", "requester", "unit_manager":
		in.Sponsor.MemberID = ""
	case "member":
		ok, err := activeMember(ctx, tx, in.Sponsor.MemberID)
		if err != nil {
			return err
		}
		if !ok {
			return formLimit("validation.portal.sponsor_member", nil, "scegli la persona che fa da sponsor")
		}
	default:
		return formLimit("validation.portal.sponsor_mode", nil, "scelta dello sponsor non valida")
	}
	return nil
}
