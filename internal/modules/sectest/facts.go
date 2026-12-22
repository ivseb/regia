package sectest

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/sectest/internal/sectestsql"
	"regia/internal/platform/i18n"
)

// Fatti per le condizioni di processi, regole e gate. Senza test di sicurezza non aggiungono niente.

func (s *Service) testFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	test, err := sectestsql.New(tx).TestFacts(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	f.Set("test_type", test.Kind)
	f.Set("outcome", test.Outcome)
	f.Set("stage", test.Stage)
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
		f.Set("next_pentest", *d.DueOn)
	}
	f.Set("pentest_overdue", d.Status == DueOverdue || d.Status == DueNever)
	return nil
}

// projectFacts: un pentest è già prenotato per il progetto.
func (s *Service) projectFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	n, err := sectestsql.New(tx).CountProjectPentests(ctx, el.ID)
	if err != nil {
		return err
	}
	f.Set("pentest_booked", n > 0)
	return nil
}

func describeFacts(eng *engine.Service) {
	yesNo := []string{"sì", "no"}
	eng.DescribeFacts(TypeKey,
		engine.FactInfo{Key: "test_type", Name: "Tipo di test", Kind: "text", Values: Kinds},
		engine.FactInfo{Key: "outcome", Name: "Esito del test", Kind: "text", Values: outcomes},
		engine.FactInfo{Key: "stage", Name: "Stadio del test", Kind: "text", Values: stages},
		engine.FactInfo{Key: "open_checklists", Name: "Voci della lista di controllo da chiudere", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "late_checklists", Name: "Voci della lista di controllo in ritardo", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "open_findings", Name: "Rilievi aperti", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "open_critical_findings", Name: "Rilievi critici aperti", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "open_high_findings", Name: "Rilievi alti aperti", Kind: "number", Example: "1"},
	)
	eng.DescribeFacts(AppType,
		engine.FactInfo{Key: "next_pentest", Name: "Data del prossimo pentest", Kind: "date", Example: "2027-06-30"},
		engine.FactInfo{Key: "pentest_overdue", Name: "Pentest scaduto o mai fatto", Kind: "bool", Values: yesNo},
	)
	eng.DescribeFacts(ProjType,
		engine.FactInfo{Key: "pentest_booked", Name: "Pentest prenotato per il progetto", Kind: "bool", Values: yesNo},
	)
}

// Testi: titolo predefinito, nomi dei tipi e avvisi della scadenza.
func init() {
	msgs := map[string]i18n.Msg{
		"sectest.title":            {It: "{kind} {apps} {year}", En: "{kind} {apps} {year}"},
		"sectest.kind.pentest":     {It: "Pentest", En: "Penetration test"},
		"sectest.kind.dast":        {It: "DAST", En: "DAST"},
		"sectest.kind.code_review": {It: "Revisione del codice", En: "Code review"},
		"sectest.kind.audit":       {It: "Audit di sicurezza", En: "Security audit"},
	}
	for _, k := range Kinds {
		name := map[string][2]string{
			"pentest":     {"pentest", "penetration test"},
			"dast":        {"DAST", "DAST"},
			"code_review": {"revisione del codice", "code review"},
			"audit":       {"audit di sicurezza", "security audit"},
		}[k]
		msgs["notify.vuln.sectest_due_"+k] = i18n.Msg{It: "Il prossimo " + name[0] + " di {key} è da fare entro il {due}", En: "The next " + name[1] + " of {key} is due by {due}"}
		msgs["notify.vuln.sectest_overdue_"+k] = i18n.Msg{It: "Il " + name[0] + " di {key} è scaduto il {due}", En: "The " + name[1] + " of {key} was due on {due}"}
	}
	i18n.Register(msgs)
}
