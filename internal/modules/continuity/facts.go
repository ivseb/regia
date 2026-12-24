package continuity

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/continuity/internal/continuitysql"
)

// Fatti per le condizioni di processi, regole e automazioni. Si calcolano solo se il modulo è
// preparato: altrimenti non aggiungono niente (e non costano query).

func (s *Service) readyModel(ctx context.Context, tx pgx.Tx) (*model, error) {
	return engine.SharedRead(ctx, sharedModel{}, func() (*model, error) {
		ok, err := isReady(ctx, tx)
		if err != nil || !ok {
			return nil, err
		}
		return loadModel(ctx, tx, s.Now())
	})
}

// sharedModel tiene il modello per chi legge i fatti di molte applicazioni di fila: è lo stesso per tutte.
type sharedModel struct{}

func (s *Service) appFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	m, err := s.readyModel(ctx, tx)
	if err != nil || m == nil {
		return err
	}
	a, ok := m.apps[el.ID]
	if !ok {
		return nil
	}
	r := m.required(a)
	setInt(f, "required_rto_minutes", r.RTO)
	setInt(f, "required_rpo_minutes", r.RPO)
	issues := m.appIssues(a)
	incoherent := false
	for _, i := range issues {
		switch i.Code {
		case IssueRTOOver, IssueRPOOver, IssueDepSlower:
			incoherent = true
		}
	}
	f.Set("rto_inconsistent", incoherent)
	f.Set("continuity_issues", len(issues))
	if t := m.lastDone(append([]string{a.ID}, r.Caps...)...); t != nil {
		f.Set("last_test_days", m.daysSince(*t.Executed))
	}
	f.Set("continuity_plan", m.approvedPlan(append([]string{a.ID}, r.Caps...)...))
	f.Set("bia_critical_function", r.Critical)
	return nil
}

func (s *Service) capabilityFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	m, err := s.readyModel(ctx, tx)
	if err != nil || m == nil {
		return err
	}
	bn := m.bias[el.ID]
	if bn == nil || bn.Approved == nil {
		return nil
	}
	f.Set("bia_critical", bn.Approved.Critical)
	setInt(f, "mtpd_minutes", bn.Approved.MTPD)
	setInt(f, "required_rto_minutes", bn.Approved.RTO)
	f.Set("bia_days", m.daysSince(bn.Approved.At))
	return nil
}

func (s *Service) biaFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	r, err := continuitysql.New(tx).BIAFacts(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	f.Set("critical", r.Critical)
	setInt(f, "mtpd_minutes", intOf(r.MtpdMinutes))
	setInt(f, "rto_minutes", intOf(r.RtoMinutes))
	setInt(f, "rpo_minutes", intOf(r.RpoMinutes))
	return nil
}

func (s *Service) testFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	r, err := continuitysql.New(tx).TestFacts(ctx, el.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	f.Set("test_type", r.TestType)
	f.Set("outcome", r.Outcome)
	setInt(f, "measured_rto_minutes", intOf(r.RtoMeasuredMinutes))
	setInt(f, "measured_rpo_minutes", intOf(r.RpoMeasuredMinutes))
	return nil
}

func describeFacts(eng *engine.Service) {
	yesNo := []string{"sì", "no"}
	eng.DescribeFacts(AppType,
		engine.FactInfo{Key: "required_rto_minutes", Name: "RTO richiesto dalle BIA (minuti)", Kind: "number", Example: "240"},
		engine.FactInfo{Key: "required_rpo_minutes", Name: "RPO richiesto dalle BIA (minuti)", Kind: "number", Example: "60"},
		engine.FactInfo{Key: "rto_inconsistent", Name: "RTO o RPO incoerente con BIA o dipendenze", Kind: "bool", Values: yesNo},
		engine.FactInfo{Key: "continuity_issues", Name: "Incoerenze della continuità", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "last_test_days", Name: "Giorni dall'ultimo test di resilienza", Kind: "number", Example: "365"},
		engine.FactInfo{Key: "continuity_plan", Name: "Piano di continuità approvato", Kind: "bool", Values: yesNo},
		engine.FactInfo{Key: "bia_critical_function", Name: "Funzione critica secondo la BIA", Kind: "bool", Values: yesNo},
	)
	eng.DescribeFacts(CapabilityType,
		engine.FactInfo{Key: "bia_critical", Name: "Funzione critica o importante (BIA)", Kind: "bool", Values: yesNo},
		engine.FactInfo{Key: "mtpd_minutes", Name: "MTPD della BIA (minuti)", Kind: "number", Example: "1440"},
		engine.FactInfo{Key: "required_rto_minutes", Name: "RTO richiesto dalla BIA (minuti)", Kind: "number", Example: "240"},
		engine.FactInfo{Key: "bia_days", Name: "Giorni dall'approvazione della BIA", Kind: "number", Example: "200"},
	)
	eng.InputFacts(BIAType, "critical", "mtpd_minutes", "rto_minutes", "rpo_minutes")
	eng.InputFacts(ResTestType, "test_type", "outcome", "measured_rto_minutes", "measured_rpo_minutes")
	eng.DescribeFacts(BIAType,
		engine.FactInfo{Key: "critical", Name: "Funzione critica o importante", Kind: "bool", Values: yesNo},
		engine.FactInfo{Key: "mtpd_minutes", Name: "MTPD (minuti)", Kind: "number", Example: "1440"},
		engine.FactInfo{Key: "rto_minutes", Name: "RTO (minuti)", Kind: "number", Example: "240"},
		engine.FactInfo{Key: "rpo_minutes", Name: "RPO (minuti)", Kind: "number", Example: "60"},
	)
	eng.DescribeFacts(ResTestType,
		engine.FactInfo{Key: "test_type", Name: "Tipo di test", Kind: "text"},
		engine.FactInfo{Key: "outcome", Name: "Esito del test", Kind: "text", Values: outcomes,
			ValueNames: map[string]string{OutcomePassed: "superato", OutcomeFindings: "superato con rilievi", OutcomeFailed: "non superato"}},
		engine.FactInfo{Key: "measured_rto_minutes", Name: "RTO misurato (minuti)", Kind: "number", Example: "180"},
		engine.FactInfo{Key: "measured_rpo_minutes", Name: "RPO misurato (minuti)", Kind: "number", Example: "30"},
	)
}

// setInt imposta un fatto numerico solo se il valore c'è (Set non conosce *int).
func setInt(f engine.Facts, key string, p *int) {
	if p != nil {
		f.Set(key, *p)
	}
}
