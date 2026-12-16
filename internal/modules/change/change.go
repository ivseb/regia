// Package change è il change di esercizio come elemento con processo (ondata 3, capacità C6).
//
// Ogni riga dell'anagrafica `changes` (kind «change») ha il suo elemento di tipo «change», nello spazio CHG:
// classe, impatto ed esposizione (da cui il rischio), finestra, strategia di rollback, osservazione dopo il
// rilascio e consegna all'esercizio. Il processo è
//
//	Registrato → In autorizzazione → Autorizzato → In attuazione → In osservazione → Consegnato all'esercizio → Chiuso
//
// con Respinto, Annullato e Rollback eseguito fuori percorso. Il modulo:
//   - segna l'autorizzazione sull'anagrafica (devsecops.SetChangeAuthorized) quando il change entra in
//     «Autorizzato», con la via giusta (modello standard, responsabile, CAB, CAB ristretto), e la toglie se è
//     respinto o annullato: è ciò che il gate «change approvato» legge, anche senza richiesta;
//   - dà un elemento a ogni change che nasce da un rilascio, un deploy o un piano (evento
//     devsecops.EventChange) e, la prima volta in un'organizzazione, a quelli che già c'erano;
//   - porta il change in attuazione e in osservazione quando un rilascio riesce in produzione (evento
//     devsecops.EventChangeInProduction);
//   - tiene le verifiche dopo il rilascio (change_verifications) e ne fa fatti per i passaggi;
//   - espone i fatti del change a condizioni e cancelli, e lascia agli altri moduli l'aggancio per i modelli
//     standard (ModelCheck) e altri fatti (engine.Service.Facts accetta più fornitori per tipo).
package change

import (
	"context"
	"fmt"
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
// non lo è). Lo imposta il modulo dei modelli standard (ondata 3, agente B); il predefinito non ne conosce
// nessuno. Lo usano il fatto modello_standard_valido e, di conseguenza, il passaggio «Autorizza con il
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
		engine.FactInfo{Key: "autorizzato", Name: "Il change è autorizzato", Kind: "bool", Values: yn},
		engine.FactInfo{Key: "via_autorizzazione", Name: "Via dell'autorizzazione", Kind: "text",
			Values: []string{devsecops.ChangeViaStandard, devsecops.ChangeViaResponsabile, devsecops.ChangeViaCAB, devsecops.ChangeViaCABRistretto, devsecops.ChangeViaEsterno}},
		engine.FactInfo{Key: "modello_standard_valido", Name: "Segue un modello standard valido", Kind: "bool", Values: yn},
		engine.FactInfo{Key: "modello_standard_perche", Name: "Perché il modello standard non vale", Kind: "text"},
		engine.FactInfo{Key: "verifiche_aperte", Name: "Verifiche dopo il rilascio ancora da fare", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "verifiche_ko", Name: "Verifiche dopo il rilascio con esito negativo", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "in_produzione", Name: "È stato rilasciato in produzione", Kind: "bool", Values: yn},
		engine.FactInfo{Key: "osservazione_fine", Name: "Fine del periodo di osservazione", Kind: "date", Example: "2027-01-15"},
		engine.FactInfo{Key: "osservazione_finita", Name: "Il periodo di osservazione è finito", Kind: "bool", Values: yn},
	)
}

// facts sono i fatti del change per condizioni e cancelli.
func (s *Service) facts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	ca, err := devsecops.ChangeAuthorizationByElement(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	f.Set("autorizzato", ca.Authorized())
	if ca.Authorized() {
		f.Set("via_autorizzazione", ca.Via)
	}
	if skip, _ := ctx.Value(skipModelKey{}).(bool); !skip {
		ok, why, err := ModelCheck(ctx, tx, el)
		if err != nil {
			return err
		}
		f.Set("modello_standard_valido", ok)
		if !ok && why != "" {
			f.Set("modello_standard_perche", why)
		}
	}
	var open, ko int
	if ca != nil {
		if err := tx.QueryRow(ctx, `select count(*) filter (where outcome = 'da_fare'), count(*) filter (where outcome = 'ko')
			from change_verifications where change_id = $1`, ca.ID).Scan(&open, &ko); err != nil {
			return err
		}
	}
	f.Set("verifiche_aperte", open)
	f.Set("verifiche_ko", ko)
	at, err := s.productionAt(ctx, tx, ca)
	if err != nil {
		return err
	}
	f.Set("in_produzione", at != nil)
	if at != nil {
		end := at.Add(time.Duration(observeDays(el)) * 24 * time.Hour)
		f.Set("osservazione_fine", end)
		f.Set("osservazione_finita", !s.Now().Before(end))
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

func errf(format string, a ...any) error { return fmt.Errorf("change: "+format, a...) }
