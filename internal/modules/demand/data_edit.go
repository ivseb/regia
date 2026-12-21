package demand

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// Modifica dei dati della domanda dopo la creazione.
//
//   - Tutti i dati si cambiano dopo la creazione, non solo la stima (motivazione, obbligo normativo,
//     scadenza normativa, data desiderata) e le date si svuotano. Un «obbligo» sbagliato resterebbe per
//     sempre in testa alla graduatoria: chi lo cambia scrive perché.
//   - Una richiesta già approvata ha un importo approvato. Chi ne cambia la stima scrive perché; se
//     la stima massima supera l'approvato la storia e il registro lo dicono («supera l'approvato di X:
//     serve una nuova approvazione») e la Sintesi lo mostra a chi decide.

//
// Blocchi per fase (engine/fields_blocks.go): dove il processo blocca un dato dopo una fase (nel processo
// di partenza stima, obbligo, scadenza normativa, driver e unità dall'Approvazione in poi), la modifica è
// rifiutata per tutti con il rimedio: riportare la richiesta indietro con «Correggi la fase», così ripassa
// dall'approvazione. Le organizzazioni che non hanno accettato i blocchi mantengono la motivazione e la
// segnalazione dell'importo oltre l'approvato.

// checkLocks rifiuta i dati che cambiano davvero e sono bloccati nella fase della richiesta. La chiave del
// blocco è quella del fatto (estimate_max, driver, unita…).
func (s *Service) checkLocks(ctx context.Context, tx pgx.Tx, el *engine.Element, d Data) error {
	var cur struct {
		unit, driver      *string
		mandatory         bool
		deadline, desired *string
		low, high         *int64
		days              *float64
		currency          string
	}
	err := tx.QueryRow(ctx, `select requesting_unit_id::text, driver, is_mandatory, to_char(regulatory_deadline, 'YYYY-MM-DD'),
		to_char(desired_date, 'YYYY-MM-DD'), estimate_low_cents, estimate_high_cents, estimate_effort_days::float8, currency
		from ext_demand where element_id = $1`, el.ID).Scan(&cur.unit, &cur.driver, &cur.mandatory, &cur.deadline, &cur.desired,
		&cur.low, &cur.high, &cur.days, &cur.currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	str := func(next, now *string) bool { // "" svuota
		if next == nil {
			return false
		}
		if now == nil {
			return *next != ""
		}
		return *next != *now
	}
	var keys []string
	add := func(changed bool, key string) {
		if changed {
			keys = append(keys, key)
		}
	}
	add(d.EstimateLowCents != nil && (cur.low == nil || *d.EstimateLowCents != *cur.low), "estimate_min")
	add(d.EstimateHighCents != nil && (cur.high == nil || *d.EstimateHighCents != *cur.high), "estimate_max")
	// Svuotare una stima è cambiarla: vale lo stesso blocco.
	add(d.clears("estimate_low_cents") && cur.low != nil, "estimate_min")
	add(d.clears("estimate_high_cents") && cur.high != nil, "estimate_max")
	add(d.clears("estimate_effort_days") && cur.days != nil, "person_days")
	add(d.IsMandatory != nil && *d.IsMandatory != cur.mandatory, "mandatory")
	add(str(d.RegulatoryDeadline, cur.deadline), "regulatory_deadline")
	add(str(d.Driver, cur.driver), "driver")
	add(str(d.RequestingUnitID, cur.unit), "unit")
	add(d.EstimateEffortDays != nil && (cur.days == nil || *d.EstimateEffortDays != *cur.days), "person_days")
	add(str(d.DesiredDate, cur.desired), "desired_date")
	add(d.periodChanges(el), lockPeriod)
	add(d.Currency != nil && *d.Currency != cur.currency, "currency")
	return s.eng.CheckDataLocks(ctx, tx, el, keys...)
}

// changeCheck è ciò che la modifica cambia rispetto a ora.
type changeCheck struct {
	approved  *int64 // importo dell'ultima approvazione della richiesta (nil = mai approvata)
	high      *int64 // stima massima di adesso
	estimate  bool   // la stima cambia
	mandatory bool   // l'obbligo normativo cambia
	// had: le stime che oggi hanno un valore, per nome di colonna (svuotarne una vuota non è una modifica).
	had map[string]bool
}

// ApprovedAmount è l'importo dell'ultima approvazione di fase della richiesta (nil se mai approvata).
func ApprovedAmount(ctx context.Context, tx pgx.Tx, elementID string) (*int64, error) {
	var amount *int64
	err := tx.QueryRow(ctx, `select amount_cents from approval_requests
		where element_id = $1 and subject = 'stage_gate' and status in ('approved', 'approved_with_conditions')
		order by closed_at desc nulls last limit 1`, elementID).Scan(&amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return amount, err
}

func (s *Service) checkChange(ctx context.Context, tx pgx.Tx, elementID string, d *Data) (changeCheck, error) {
	var c changeCheck
	var low *int64
	var days *float64
	var mandatory bool
	// Un altro aggiornamento parziale non deve cambiare il limite che abbiamo
	// letto fra il controllo dell'intervallo e il salvataggio.
	if err := tx.QueryRow(ctx, `select estimate_low_cents, estimate_high_cents, estimate_effort_days::float8, is_mandatory from ext_demand where element_id = $1 for update`, elementID).
		Scan(&low, &c.high, &days, &mandatory); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	if err := d.validateRange(ctx, low, c.high); err != nil {
		return c, err
	}
	c.had = map[string]bool{"estimate_low_cents": low != nil, "estimate_high_cents": c.high != nil, "estimate_effort_days": days != nil}
	differs := func(next *int64, cur *int64) bool { return next != nil && (cur == nil || *next != *cur) }
	c.estimate = differs(d.EstimateHighCents, c.high) || differs(d.EstimateLowCents, low) ||
		(d.clears("estimate_high_cents") && c.high != nil) || (d.clears("estimate_low_cents") && low != nil)
	c.mandatory = d.IsMandatory != nil && *d.IsMandatory != mandatory
	var err error
	if c.approved, err = ApprovedAmount(ctx, tx, elementID); err != nil {
		return c, err
	}
	reason := ""
	if d.Reason != nil {
		reason = strings.TrimSpace(*d.Reason)
		d.Reason = &reason
	}
	if reason == "" {
		d.Reason = nil
		if c.mandatory {
			return c, engine.InvalidCode("validation.demand.reason_mandatory", "reason",
				"scrivi perché cambia l'obbligo normativo: sposta la richiesta in graduatoria e resta nella storia")
		}
		if c.estimate && c.approved != nil {
			return c, engine.InvalidParams("validation.demand.reason_after_approval", "reason", map[string]any{"approved_cents": *c.approved},
				"la richiesta è già approvata per %s: scrivi perché cambia la stima", euros(*c.approved))
		}
	}
	return c, nil
}

// recordOver scrive nella storia e nel registro che la stima supera l'importo approvato.
func (s *Service) recordOver(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, c changeCheck, d Data) error {
	if c.approved == nil || d.EstimateHighCents == nil || *d.EstimateHighCents <= *c.approved {
		return nil
	}
	if c.high != nil && *c.high > *c.approved && *d.EstimateHighCents <= *c.high {
		return nil // era già oltre e non sale: niente di nuovo da dire
	}
	excess := *d.EstimateHighCents - *c.approved
	reason := ""
	if d.Reason != nil {
		reason = *d.Reason
	}
	payload := map[string]any{"approved_cents": *c.approved, "estimate_cents": *d.EstimateHighCents, "excess_cents": excess, "reason": reason}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "field", "estimate_over", payload, nil); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "demand.estimate_over_approved", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

// euros formatta centesimi come importo in euro per i messaggi (120.000 €).
func euros(c int64) string {
	units := fmt.Sprint(c / 100)
	var b strings.Builder
	for i, r := range units {
		if i > 0 && (len(units)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return b.String() + " €"
}
