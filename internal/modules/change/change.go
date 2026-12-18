package change

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops"
)

const (
	TypeKey  = "change"
	SpaceKey = "CHG"

	// Ruoli sull'elemento.
	RoleChangeManager  = "change_manager"
	RoleApplicationOwn = "application_owner"
	RoleOperationsOwn  = "operations_owner"

	// RelConcerns: change → applicazione.
	RelConcerns = "change_concerns"

	// ActionRegister è l'azione di processo che iscrive il change nell'anagrafica dei rilasci.
	ActionRegister = "change_register"

	// Politica di approvazione dell'autorizzazione: stage = nome della fase d'arrivo.
	PolicyName  = "Autorizzazione del change"
	PolicyStage = PhaseInAuthorization

	// Chiavi dei campi (le usano anche gli altri moduli e il seed: non si rinominano).
	FieldClass         = "classe_change"
	FieldImpact        = "impatto_change"
	FieldExposure      = "esposizione_change"
	FieldRisk          = "rischio_change"
	FieldModel         = "modello_standard"
	FieldWindowStart   = "finestra_inizio"
	FieldWindowEnd     = "finestra_fine"
	FieldInstructions  = "istruzioni_deploy"
	FieldRollback      = "strategia_rollback"
	FieldConfiguration = "file_configurazione"
	FieldObserveDays   = "giorni_osservazione"
	FieldOutcome       = "esito_change"

	// Fasi del processo.
	PhaseRegistered      = "Registrato"
	PhaseInAuthorization = "In autorizzazione"
	PhaseAuthorized      = "Autorizzato"
	PhaseInExecution     = "In attuazione"
	PhaseObserving       = "In osservazione"
	PhaseHandedOver      = "Consegnato all'esercizio"
	PhaseClosed          = "Chiuso"
	PhaseRejected        = "Respinto"
	PhaseCancelled       = "Annullato"
	PhaseRolledBack      = "Rollback eseguito"

	// Transizioni con un nome nel contratto con gli altri moduli.
	TransitionRequest  = "Chiedi l'autorizzazione"
	TransitionStandard = "Autorizza con il modello standard"
	TransitionRollback = "Esegui il rollback"
	TransitionHandover = "Consegna all'esercizio"

	OutcomeRolledBack = "Rollback eseguito"

	defaultObserveDays = 3
)

// ModelCheck dice se il change segue un modello standard valido: ok, e il perché in parole (utile quando
// non lo è). Lo imposta il modulo dei modelli standard; il predefinito non ne conosce
// nessuno. Lo usano il fatto standard_model_valid e, di conseguenza, il passaggio «Autorizza con il
// modello standard». Va impostato una volta, all'avvio, prima di servire le richieste.
var ModelCheck = func(ctx context.Context, tx pgx.Tx, el *engine.Element) (ok bool, why string, err error) {
	return false, "nessun catalogo dei modelli standard", nil
}

// Service è il modulo.
type Service struct {
	eng *engine.Service
	ap  *approval.Service
	Now func() time.Time
}

// Register collega il modulo al motore: fatti, azione di registrazione, reazioni alle transizioni e agli
// eventi dell'anagrafica dei rilasci, pacchetto di partenza del processo. ap può essere nil (nei test del
// solo motore): senza, le transizioni con approvazione non si aprono.
func Register(eng *engine.Service, ap *approval.Service) *Service {
	s := &Service{eng: eng, ap: ap, Now: time.Now}
	eng.Facts(TypeKey, s.facts)
	eng.Facts(TypeKey, s.condFacts)
	describe(eng)
	describeModelFacts(eng)
	eng.Action(ActionRegister, s.actionRegister)
	eng.DescribeAction(engine.ActionSchema{Kind: ActionRegister, Name: "Iscrivi il change nell'anagrafica dei rilasci",
		Description: "Dà al change un numero nell'anagrafica dei rilasci, quello che le pipeline e il gate di rilascio usano.", Fields: []engine.ActionField{}})
	eng.OnTransition(s.onTransition)
	if ap != nil {
		ap.Guard = guardScope
	}
	eng.On(devsecops.EventChange, s.onNoted)
	eng.On(devsecops.EventChangeInProduction, s.onInProduction)
	eng.On(devsecops.EventChangePlanned, s.onPlanned)
	raw, err := starters.ReadFile("starter/change_standard.json")
	if err != nil {
		panic(err)
	}
	eng.Starter(raw)
	return s
}

func describe(eng *engine.Service) {
	yn := []string{"sì", "no"}
	eng.DescribeFacts(TypeKey,
		engine.FactInfo{Key: "authorized", Name: "Il change è autorizzato", Kind: "bool", Values: yn},
		engine.FactInfo{Key: "via_authorization", Name: "Via dell'autorizzazione", Kind: "text",
			Values: []string{devsecops.ChangeViaStandard, devsecops.ChangeViaOwner, devsecops.ChangeViaCAB, devsecops.ChangeViaRestrictedCAB, devsecops.ChangeViaExternal},
			ValueNames: map[string]string{
				devsecops.ChangeViaStandard: "modello standard", devsecops.ChangeViaOwner: "responsabile dell'applicazione",
				devsecops.ChangeViaCAB: "CAB in seduta", devsecops.ChangeViaRestrictedCAB: "CAB ristretto", devsecops.ChangeViaExternal: "sistema esterno",
			}},
		engine.FactInfo{Key: "standard_model_valid", Name: "Segue un modello standard valido", Kind: "bool", Values: yn},
		engine.FactInfo{Key: "standard_model_reason", Name: "Perché il modello standard non vale", Kind: "text"},
		engine.FactInfo{Key: "open_verifications", Name: "Verifiche dopo il rilascio ancora da fare", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "failed_verifications", Name: "Verifiche dopo il rilascio con esito negativo", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "in_production", Name: "È stato rilasciato in produzione", Kind: "bool", Values: yn},
		engine.FactInfo{Key: "observation_end", Name: "Fine del periodo di osservazione", Kind: "date", Example: "2027-01-15"},
		engine.FactInfo{Key: "observation_ended", Name: "Il periodo di osservazione è finito", Kind: "bool", Values: yn},
	)
}

// facts sono i fatti del change per condizioni e cancelli.
func (s *Service) facts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	ca, err := devsecops.ChangeAuthorizationByElement(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	f.Set("authorized", ca.Authorized())
	if ca.Authorized() {
		f.Set("via_authorization", ca.Via)
	}
	if skip, _ := ctx.Value(skipModelKey{}).(bool); !skip {
		ok, why, err := ModelCheck(ctx, tx, el)
		if err != nil {
			return err
		}
		f.Set("standard_model_valid", ok)
		if !ok && why != "" {
			f.Set("standard_model_reason", why)
		}
	}
	var open, ko int
	if ca != nil {
		if err := tx.QueryRow(ctx, `select count(*) filter (where outcome = 'todo'), count(*) filter (where outcome = 'ko')
			from change_verifications where change_id = $1`, ca.ID).Scan(&open, &ko); err != nil {
			return err
		}
	}
	f.Set("open_verifications", open)
	f.Set("failed_verifications", ko)
	at, err := s.productionAt(ctx, tx, ca)
	if err != nil {
		return err
	}
	f.Set("in_production", at != nil)
	if at != nil {
		end := at.Add(time.Duration(observeDays(el)) * 24 * time.Hour)
		f.Set("observation_end", end)
		f.Set("observation_ended", !s.Now().Before(end))
	}
	return nil
}

// productionAt è l'istante dell'ultimo deploy riuscito in produzione del change (nil = non ancora in produzione).
func (s *Service) productionAt(ctx context.Context, tx pgx.Tx, ca *devsecops.ChangeAuth) (*time.Time, error) {
	if ca == nil {
		return nil, nil
	}
	var at *time.Time
	err := tx.QueryRow(ctx, `select max(d.started_at) from deployments_live d
		join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
		where d.change_id = $1 and e.is_production and d.status = 'succeeded'`, ca.ID).Scan(&at)
	return at, err
}

// observeDays: i giorni di osservazione del change (3 se il campo non c'è).
func observeDays(el *engine.Element) int {
	switch v := el.Fields[FieldObserveDays].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return defaultObserveDays
}
