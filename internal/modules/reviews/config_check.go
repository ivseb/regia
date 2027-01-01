package reviews

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reviews/internal/reviewsql"
)

func validateOutcomes(os []Outcome) error {
	if len(os) == 0 {
		return engine.Required("outcomes", "serve almeno un esito")
	}
	seen := map[string]bool{}
	pos := false
	for i, o := range os {
		if !keyRe.MatchString(o.Key) {
			return engine.InvalidCode("validation.reviews.outcome_key_invalid", fmt.Sprintf("outcomes[%d].key", i), "chiave non valida (minuscole, cifre e _)")
		}
		if seen[o.Key] {
			return engine.InvalidParams("validation.reviews.outcome_repeated", fmt.Sprintf("outcomes[%d].key", i), map[string]any{"key": o.Key}, "esito %q ripetuto", o.Key)
		}
		seen[o.Key] = true
		if strings.TrimSpace(o.Label) == "" {
			return engine.Required(fmt.Sprintf("outcomes[%d].label", i), "etichetta obbligatoria")
		}
		switch o.Polarity {
		case "positive", "conditional":
			pos = true
		case "negative":
		default:
			return engine.InvalidCode("validation.reviews.polarity_invalid", fmt.Sprintf("outcomes[%d].polarity", i), "polarità non ammessa (positive, conditional, negative)")
		}
	}
	if !pos {
		return engine.Required("outcomes", "serve almeno un esito favorevole")
	}
	return nil
}

func (in *TypeInput) check(ctx context.Context, tx pgx.Tx) error {
	if err := in.resolveUnit(ctx, tx); err != nil {
		return err
	}
	if err := in.checkBounds(); err != nil {
		return err
	}
	if in.Outcomes != nil {
		if err := validateOutcomes(in.Outcomes); err != nil {
			return err
		}
	}
	if in.TemplateKey != nil {
		ok, err := reviewsql.New(tx).TemplateKeyExists(ctx, *in.TemplateKey)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound("template_key", "template", "modello di questionario %q inesistente", *in.TemplateKey)
		}
	}
	if err := checkRoles(ctx, tx, "owner_roles", in.OwnerRoles); err != nil {
		return err
	}
	return checkRoles(ctx, tx, "watch_roles", in.WatchRoles)
}

// checkRoles controlla che i ruoli indicati esistano.
func checkRoles(ctx context.Context, tx pgx.Tx, field string, roles []string) error {
	for i, r := range roles {
		ok, err := reviewsql.New(tx).ObjectRoleExists(ctx, r)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound(fmt.Sprintf("%s[%d]", field, i), "role", "ruolo %q inesistente", r)
		}
	}
	return nil
}

// resolveUnit porta chi valuta (una competenza, oppure un'unità indicata per codice o per id) all'id dell'unità; vuoto se
// la competenza non ne ha ancora una.
func (in *TypeInput) resolveUnit(ctx context.Context, tx pgx.Tx) error {
	if in.Team != nil && in.UnitID == nil {
		unit, err := reviewsql.New(tx).AdviceAreaUnit(ctx, *in.Team)
		if err == nil {
			in.area, in.UnitID = in.Team, &unit
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	if in.Team != nil && in.UnitID == nil {
		t, err := teamOf(ctx, tx, *in.Team)
		if errors.Is(err, engine.ErrNotFound) {
			return engine.NotFound("team", "unit", "unità %q inesistente", *in.Team)
		}
		if err != nil {
			return err
		}
		in.UnitID = &t.ID
	} else if in.UnitID != nil && *in.UnitID != "" {
		t, err := teamOf(ctx, tx, *in.UnitID)
		if errors.Is(err, engine.ErrNotFound) {
			return engine.NotFound("unit_id", "unit", "unità %q inesistente", *in.UnitID)
		}
		if err != nil {
			return err
		}
		in.UnitID = &t.ID
	}
	return nil
}

// checkBounds controlla i limiti dei numeri, la lunghezza del nome, l'ambito e chi decide.
func (in *TypeInput) checkBounds() error {
	if in.SLADays != nil && (*in.SLADays < 1 || *in.SLADays > 250) {
		return engine.OutOfRange("sla_days", 1, 250, "lo SLA va da 1 a 250 giorni lavorativi")
	}
	if in.ReminderDays != nil && (*in.ReminderDays < 0 || *in.ReminderDays > 60) {
		return engine.OutOfRange("reminder_days", 0, 60, "il sollecito va da 0 a 60 giorni lavorativi prima della scadenza")
	}
	if in.EscalationDays != nil && (*in.EscalationDays < 0 || *in.EscalationDays > 120) {
		return engine.OutOfRange("escalation_days", 1, 120, "l'escalation va da 1 a 120 giorni lavorativi di ritardo (0 = nessuna)")
	}
	if in.CompileDays != nil && (*in.CompileDays < 0 || *in.CompileDays > 250) {
		return engine.OutOfRange("compile_days", 0, 250, "chi compila ha da 1 a 250 giorni lavorativi (0 = nessun termine)")
	}
	if in.WatchDays != nil && (*in.WatchDays < 0 || *in.WatchDays > 120) {
		return engine.OutOfRange("watch_days", 0, 120, "l'avviso agli altri parte da 1 a 120 giorni lavorativi di ritardo (0 = nessuno)")
	}
	if in.Name != nil {
		if n := strings.TrimSpace(*in.Name); n == "" || len(n) > 120 {
			return engine.TooLong("name", 120, "nome obbligatorio (massimo 120 caratteri)")
		}
	}
	if in.Scope != nil && !slices.Contains([]string{ScopeRequest, ScopeImpact, ScopeProject, ScopeWorkPackage}, *in.Scope) {
		return engine.InvalidValue("scope", "ambito non ammesso (request, impact, project, work_package)")
	}
	if in.Deciders != nil && *in.Deciders != "team" && *in.Deciders != "lead" {
		return engine.InvalidCode("validation.reviews.deciders", "deciders", "chi decide: team oppure lead")
	}
	return nil
}
