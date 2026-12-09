package sectest

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/i18n"
)

// Fatti per le condizioni di processi, regole e gate. Senza test di sicurezza non aggiungono niente.

func (s *Service) testFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	var kind, stage string
	var outcome *string
	err := tx.QueryRow(ctx, `select kind, stage, outcome from ext_security_test where element_id = $1`, el.ID).Scan(&kind, &stage, &outcome)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	f.Set("tipo_test", kind)
	f.Set("esito", outcome)
	f.Set("stadio", stage)
	c, err := s.counts(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	for k, v := range c {
		f.Set(k, v)
	}
	return nil
}

// appFacts: la scadenza del prossimo pentest secondo la criticità dell'applicazione.
func (s *Service) appFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	items, err := s.dueRows(ctx, tx, el.ID, "pentest", 0)
	if err != nil || len(items) == 0 {
		return err
	}
	d := items[0]
	if d.DueOn != nil {
		f.Set("prossimo_pentest", *d.DueOn)
	}
	f.Set("pentest_scaduto", d.Status == DueOverdue || d.Status == DueNever)
	return nil
}

// projectFacts: un pentest è già prenotato per il progetto.
func (s *Service) projectFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from ext_security_test where project_element_id = $1 and stage <> 'cancelled' and kind = 'pentest'`, el.ID).Scan(&n); err != nil {
		return err
	}
	f.Set("pentest_prenotato", n > 0)
	return nil
}

func describeFacts(eng *engine.Service) {
	yesNo := []string{"sì", "no"}
	eng.DescribeFacts(TypeKey,
		engine.FactInfo{Key: "tipo_test", Name: "Tipo di test", Kind: "text", Values: Kinds},
		engine.FactInfo{Key: "esito", Name: "Esito del test", Kind: "text", Values: outcomes},
		engine.FactInfo{Key: "stadio", Name: "Stadio del test", Kind: "text", Values: stages},
		engine.FactInfo{Key: "checklist_aperte", Name: "Voci della lista di controllo da chiudere", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "checklist_in_ritardo", Name: "Voci della lista di controllo in ritardo", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "rilievi_aperti", Name: "Rilievi aperti", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "rilievi_critici_aperti", Name: "Rilievi critici aperti", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "rilievi_alti_aperti", Name: "Rilievi alti aperti", Kind: "number", Example: "1"},
	)
	eng.DescribeFacts(AppType,
		engine.FactInfo{Key: "prossimo_pentest", Name: "Data del prossimo pentest", Kind: "date", Example: "2027-06-30"},
		engine.FactInfo{Key: "pentest_scaduto", Name: "Pentest scaduto o mai fatto", Kind: "bool", Values: yesNo},
	)
	eng.DescribeFacts(ProjType,
		engine.FactInfo{Key: "pentest_prenotato", Name: "Pentest prenotato per il progetto", Kind: "bool", Values: yesNo},
	)
}

// Testi: titolo predefinito, nomi dei tipi e avvisi della scadenza.
func init() {
	msgs := map[string]i18n.Msg{
		"sectest.title":                 {It: "{kind} {apps} {year}", En: "{kind} {apps} {year}"},
		"sectest.kind.pentest":          {It: "Pentest", En: "Penetration test"},
		"sectest.kind.dast":             {It: "DAST", En: "DAST"},
		"sectest.kind.revisione_codice": {It: "Revisione del codice", En: "Code review"},
		"sectest.kind.audit":            {It: "Audit di sicurezza", En: "Security audit"},
	}
	for _, k := range Kinds {
		name := map[string][2]string{
			"pentest":          {"pentest", "penetration test"},
			"dast":             {"DAST", "DAST"},
			"revisione_codice": {"revisione del codice", "code review"},
			"audit":            {"audit di sicurezza", "security audit"},
		}[k]
		msgs["notify.vuln.sectest_due_"+k] = i18n.Msg{It: "Il prossimo " + name[0] + " di {key} è da fare entro il {due}", En: "The next " + name[1] + " of {key} is due by {due}"}
		msgs["notify.vuln.sectest_overdue_"+k] = i18n.Msg{It: "Il " + name[0] + " di {key} è scaduto il {due}", En: "The " + name[1] + " of {key} was due on {due}"}
	}
	i18n.Register(msgs)
}
