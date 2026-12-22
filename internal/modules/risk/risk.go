// Package risk è la parte di GRC dei rischi, delle terze parti e degli incidenti:
//   - rischi ICT (elemento "risk") valutati su una matrice configurabile probabilità ×
//     impatto, con rischio inerente e residuo, trattamento con piano e scadenza, accettazione
//     approvata dal motore delle approvazioni (politica "@risk_acceptance");
//   - fornitori ICT (elemento "ict_provider") con i contratti, le applicazioni servite e il
//     fatto calcolato "critico"; registro delle informazioni esportabile in CSV con colonne
//     configurabili; scadenze contrattuali con preavviso;
//   - incidenti (elemento "incident") con timeline, applicazioni impattate, classificazione
//     normativa per schemi del tenant (criteri e regola nel linguaggio di condizioni), notifiche
//     normative con le scadenze di ogni tappa, postmortem con azioni correttive (task).
//
// Come negli altri moduli nessun contenuto è nel codice: matrici, livelli, soglie, schemi,
// criteri, scadenze e politica arrivano dal pacchetto di partenza (starter/) e si
// modificano per tenant. I testi delle norme non ci sono: solo riferimenti e riassunti.
package risk

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

const (
	// RiskType è il tipo di elemento «rischio».
	RiskType = "risk"
	// IncidentType è il tipo di elemento «incidente».
	IncidentType = "incident"
	// ProviderType è il tipo di elemento «fornitore ICT».
	ProviderType = "ict_provider"
	// AppType è il tipo di elemento «applicazione», definito dal modulo dell'architettura e usato qui per i
	// rischi e gli incidenti che la toccano.
	AppType = "application" // modulo architecture
	// AssetType è il tipo di elemento «asset logico», definito dal modulo dell'architettura.
	AssetType = "logical_asset" // modulo architecture
	// ControlType è il tipo di elemento «controllo», definito dal modulo di conformità e qui usato solo per
	// nome.
	ControlType = "control" // modulo di conformità (altro ramo): solo per nome
	// TaskType è il tipo di elemento «attività», del modulo del lavoro: le azioni correttive di un incidente
	// sono attività.
	TaskType = "task" // modulo work

	// RiskSpace è la chiave dello spazio dei rischi.
	RiskSpace = "RIS"
	// IncidentSpace è la chiave dello spazio degli incidenti.
	IncidentSpace = "INC"
	// ProviderSpace è la chiave dello spazio dei fornitori ICT.
	ProviderSpace = "FOR"

	// Ruoli sugli elementi.
	RoleRiskOwner = "risk_owner" // titolare del rischio (accetta il rischio residuo)
	// RoleRiskCommittee è il ruolo del comitato rischi sul rischio, di solito assegnato al gruppo GroupRisk.
	RoleRiskCommittee = "risk_committee" // comitato rischi (di solito il gruppo Risk management)
	// RoleIncidentLead è il ruolo del responsabile dell'incidente.
	RoleIncidentLead = "incident_lead" // responsabile dell'incidente
	// RoleIncidentTeam è il ruolo della gestione incidenti sull'incidente, di solito assegnato al gruppo
	// GroupIncident.
	RoleIncidentTeam = "incident_team" // gestione incidenti (di solito il gruppo Incident management)
	// RoleProviderOwner è il ruolo del referente del fornitore.
	RoleProviderOwner = "provider_owner" // referente del fornitore

	// GroupRisk è il nome del gruppo del comitato rischi.
	GroupRisk = "Risk management"
	// GroupIncident è il nome del gruppo della gestione incidenti.
	GroupIncident = "Incident management"

	// Relazioni.
	RelRiskOf = "risk_of" // rischio → applicazione, asset o fornitore
	// RelMitigates è la relazione «controllo mitiga rischio»; dal lato del rischio si legge «mitigato da».
	RelMitigates = "mitigates" // controllo → rischio ("mitigato da" dal lato del rischio)
	// RelProvidedBy è la relazione «applicazione fornita da fornitore ICT».
	RelProvidedBy = "provided_by" // applicazione → fornitore ICT
	// RelImpacts è la relazione «incidente colpisce applicazione o asset».
	RelImpacts = "incident_impacts" // incidente → applicazione o asset
	// RelMaterializes è la relazione «incidente concretizza rischio».
	RelMaterializes = "materializes" // incidente → rischio
	// RelCorrective è la relazione «attività è azione correttiva di incidente».
	RelCorrective = "corrective_for" // task → incidente (azione correttiva)

	// Azioni delle regole di processo.
	ActionAcceptance = "risk_acceptance" // sul rischio: submitted, accepted, reopened
	// ActionIncident è l'azione di processo che porta l'incidente da uno stadio all'altro (detected,
	// classified, resolved, closed).
	ActionIncident = "incident_stage" // sull'incidente: detected, classified, resolved, closed

	// Politica e soggetto dell'approvazione dell'accettazione.
	PolicyAcceptance = "@risk_acceptance"
	// SubjectAcceptance è il soggetto delle approvazioni dell'accettazione del rischio residuo nel motore
	// delle approvazioni.
	SubjectAcceptance = "risk_acceptance"

	// PermAdmin è il permesso di amministrare il registro dei rischi e delle terze parti.
	PermAdmin = rbac.RiskAdmin
	// PermIncident è il permesso di gestire gli incidenti.
	PermIncident = rbac.IncidentManage
)

var AcceptanceRefs = []string{"submitted", "accepted", "reopened"}
var IncidentRefs = []string{"detected", "classified", "resolved", "closed"}

// Service è il modulo. Now si può sostituire nei test per scadenze e conti alla rovescia.
type Service struct {
	Eng *engine.Service
	Ap  *approval.Service
	Now func() time.Time
	// models: i modelli di change standard, avvisati quando un incidente è collegato a un change (cab.go).
	Models ChangeModels
}

// ChangeModels è ciò che serve dei modelli di change standard: se un incidente è collegato a un change
// autorizzato da un modello, il modello riceve la proposta di revoca.
type ChangeModels interface {
	OnIncidentLinked(ctx context.Context, tx pgx.Tx, actor engine.Actor, incidentID, changeElementID string) error
}

// UseChangeModels collega i modelli di change standard.
func (s *Service) UseChangeModels(m ChangeModels) { s.Models = m }

// Register collega il modulo al motore: fatti, azioni delle regole, pacchetti di partenza dei
// processi ed esito dell'approvazione dell'accettazione del rischio.
func Register(eng *engine.Service, ap *approval.Service) *Service {
	RegisterDeadlines()
	s := &Service{Eng: eng, Ap: ap, Now: time.Now}
	eng.Facts(RiskType, s.RiskFacts)
	eng.Facts(IncidentType, s.IncidentFacts)
	eng.Facts(ProviderType, s.ProviderFacts)
	eng.Facts(AppType, s.AppFacts)
	eng.Action(ActionAcceptance, s.ActionAcceptance, CheckIn(AcceptanceRefs, "stadio dell'accettazione"))
	eng.Action(ActionIncident, s.ActionIncident, CheckIn(IncidentRefs, "stadio dell'incidente"))
	if ap != nil {
		ap.OnClose(SubjectAcceptance, s.CloseAcceptance)
		ap.SeparateRequester(SubjectAcceptance)
	}
	describe(eng)
	for _, f := range processFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	return s
}

func CheckIn(allowed []string, what string) engine.ActionCheck {
	return func(_ context.Context, _ pgx.Tx, a engine.Action) ([]string, error) {
		if !slices.Contains(allowed, a.Ref) {
			return []string{fmt.Sprintf("%s %q non ammesso (%s)", what, a.Ref, strings.Join(allowed, ", "))}, nil
		}
		return nil, nil
	}
}

func describe(eng *engine.Service) {
	treat := []string{"mitigate", "accept", "transfer", "avoid"}
	eng.DescribeFacts(RiskType,
		engine.FactInfo{Key: "inherent_score", Name: "Punteggio del rischio inerente", Kind: "number", Example: "12"},
		engine.FactInfo{Key: "inherent_level", Name: "Livello del rischio inerente", Kind: "text", Example: "high"},
		engine.FactInfo{Key: "residual_score", Name: "Punteggio del rischio residuo", Kind: "number", Example: "6"},
		engine.FactInfo{Key: "residual_level", Name: "Livello del rischio residuo", Kind: "text", Example: "medium"},
		engine.FactInfo{Key: "over_threshold", Name: "Residuo oltre la soglia di attenzione", Kind: "bool", Values: []string{"sì", "no"}},
		engine.FactInfo{Key: "treatment", Name: "Trattamento", Kind: "text", Values: treat, ValueNames: Treatments},
		engine.FactInfo{Key: "treatment_plan", Name: "Piano di trattamento", Kind: "presence"},
		engine.FactInfo{Key: "treatment_due", Name: "Scadenza del trattamento", Kind: "date", Example: "2027-03-31"},
		engine.FactInfo{Key: "review", Name: "Prossima revisione", Kind: "date", Example: "2027-06-30"},
		engine.FactInfo{Key: "category", Name: "Categoria del rischio", Kind: "text", Example: "Terze parti"},
		engine.FactInfo{Key: "acceptance", Name: "Stato dell'accettazione", Kind: "text", Values: []string{"none", "pending", "accepted", "rejected", "expired"}, ValueNames: AcceptanceNames},
		engine.FactInfo{Key: "controls", Name: "Controlli che lo mitigano", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "applications", Name: "Applicazioni esposte", Kind: "text"},
		engine.FactInfo{Key: "suppliers", Name: "Fornitori esposti", Kind: "text"},
		engine.FactInfo{Key: "critical_function", Name: "Riguarda una funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "incidents", Name: "Incidenti che lo hanno concretizzato", Kind: "number", Example: "0"},
	)
	engine.ProtectType(RiskType, rbac.RiskRead)
	engine.ProtectType(IncidentType, rbac.IncidentRead)
	engine.ProtectType(ProviderType, rbac.ProviderRead)
	eng.DescribeFacts(IncidentType,
		engine.FactInfo{Key: "affected_customers", Name: "Clienti coinvolti", Kind: "number", Example: "12000"},
		engine.FactInfo{Key: "affected_customers_pct", Name: "Clienti coinvolti (%)", Kind: "number", Example: "8"},
		engine.FactInfo{Key: "duration_hours", Name: "Durata dalla rilevazione (ore)", Kind: "number", Example: "6"},
		engine.FactInfo{Key: "downtime_minutes", Name: "Fermo del servizio (minuti)", Kind: "number", Example: "90"},
		engine.FactInfo{Key: "data_loss", Name: "Perdita di dati", Kind: "text", Values: []string{"availability", "integrity", "confidentiality", "authenticity"}, ValueNames: DataLoss},
		engine.FactInfo{Key: "financial_impact", Name: "Impatto economico (euro)", Kind: "number", Example: "150000"},
		engine.FactInfo{Key: "member_states", Name: "Stati membri coinvolti", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "reputational_impact", Name: "Impatto reputazionale", Kind: "bool"},
		engine.FactInfo{Key: "critical_function", Name: "Colpisce una funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "max_criticality", Name: "Criticità massima delle applicazioni impattate", Kind: "text", Values: []string{"low", "medium", "high", "critical"}, ValueNames: engine.CriticalityValueNames},
		engine.FactInfo{Key: "applications", Name: "Applicazioni impattate", Kind: "text"},
		engine.FactInfo{Key: "cause", Name: "Causa", Kind: "text", Values: CauseCodes(), ValueNames: Causes},
		engine.FactInfo{Key: "recurring", Name: "Incidente ricorrente", Kind: "bool"},
		engine.FactInfo{Key: "major", Name: "Classificato grave o significativo da uno schema", Kind: "bool"},
		engine.FactInfo{Key: "classification", Name: "Schemi con esito positivo", Kind: "text", Example: "dora"},
		engine.FactInfo{Key: "open_notifications", Name: "Notifiche normative non ancora inviate", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "postmortem", Name: "Postmortem compilato", Kind: "presence"},
		engine.FactInfo{Key: "corrective_actions", Name: "Azioni correttive", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "open_actions", Name: "Azioni correttive aperte", Kind: "number", Example: "1"},
	)
	eng.DescribeFacts(ProviderType,
		engine.FactInfo{Key: "critical", Name: "Fornitore critico (calcolato)", Kind: "bool"},
		engine.FactInfo{Key: "critical_functions", Name: "Applicazioni con funzione critica servite", Kind: "number", Example: "1"},
		engine.FactInfo{Key: "applications", Name: "Applicazioni servite", Kind: "text"},
		engine.FactInfo{Key: "country", Name: "Paese della sede", Kind: "text", Example: "IT"},
		engine.FactInfo{Key: "intragroup", Name: "Fornitore intragruppo", Kind: "bool"},
		engine.FactInfo{Key: "substitutability", Name: "Sostituibilità", Kind: "text", Values: []string{"easy", "medium", "hard", "none"}, ValueNames: Substitutability},
		engine.FactInfo{Key: "contracts", Name: "Contratti", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "contract_end", Name: "Prima scadenza contrattuale", Kind: "date", Example: "2027-01-31"},
	)
	eng.DescribeFacts(AppType,
		engine.FactInfo{Key: "ict_suppliers", Name: "Fornitori ICT da cui dipende", Kind: "text"},
		engine.FactInfo{Key: "risks_over_threshold", Name: "Rischi oltre la soglia", Kind: "number", Example: "0"},
	)
	eng.DescribeAction(engine.ActionSchema{Kind: ActionAcceptance, Name: "Accettazione del rischio",
		Description: "Usata dal processo dei rischi: submitted apre l'approvazione secondo la politica @risk_acceptance, accepted registra l'accettazione, reopened chiude un'accettazione in corso o scaduta.",
		Fields:      []engine.ActionField{{Key: "ref", Name: "Stadio", Kind: "text", Required: true}}})
	eng.DescribeAction(engine.ActionSchema{Kind: ActionIncident, Name: "Momento dell'incidente",
		Description: "Usata dal processo degli incidenti: detected, classified (applica gli schemi di classificazione e genera le notifiche), resolved, closed.",
		Fields:      []engine.ActionField{{Key: "ref", Name: "Stadio", Kind: "text", Required: true}}})
}

func (s *Service) NowUTC() time.Time { return s.Now().UTC() }

func (s *Service) Today() time.Time {
	t := s.NowUTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Reader è un attore di sola lettura per i caricamenti interni del modulo.
func Reader(memberID string) engine.Actor {
	if memberID == "" {
		memberID = "00000000-0000-0000-0000-000000000000"
	}
	return engine.Actor{MemberID: memberID, Permissions: []string{rbac.ElementRead}}
}

func RequireRead(actor engine.Actor) error {
	if !actor.Has(rbac.ElementRead) {
		return engine.ErrForbidden
	}
	return nil
}

// Lettura per modulo (rbac/reads.go, engine/type_reads.go): il registro dei rischi, gli incidenti e
// i fornitori con i contratti si leggono con un permesso proprio. Chi non lo ha trova negli elenchi solo
// ciò in cui è coinvolto; cruscotto, esportazioni e contratti chiedono il permesso.

// SeesAll dice se l'attore legge per permesso tutti gli elementi del tipo.
func SeesAll(actor engine.Actor, typeKey string) bool { return engine.CanReadType(actor, typeKey) }

// RequireType: serve il permesso di lettura del tipo (oltre a element.read).
func RequireType(actor engine.Actor, typeKey string) error {
	if !actor.Has(rbac.ElementRead) || !SeesAll(actor, typeKey) {
		return engine.ErrForbidden
	}
	return nil
}

func RequireAdmin(actor engine.Actor) error {
	if !actor.Has(PermAdmin) {
		return engine.ErrForbidden
	}
	return nil
}

func RequireIncident(actor engine.Actor) error {
	if !actor.Has(PermIncident) {
		return engine.ErrForbidden
	}
	return nil
}

func Audited(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entity, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

func TypeExists(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	return risksql.New(tx).ElementTypeExists(ctx, key)
}

// ResolveTyped trova un elemento per chiave o id e controlla il tipo.
func (s *Service) ResolveTyped(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, typeKey string) (*engine.Element, error) {
	el, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if el.TypeKey != typeKey {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// Relate crea una relazione (idempotente) e la registra nella storia di entrambi gli elementi.
func Relate(ctx context.Context, tx pgx.Tx, actor engine.Actor, relKey, sourceID, targetID string) (bool, error) {
	n, err := risksql.New(tx).AddRelation(ctx, risksql.AddRelationParams{ID: db.NewID(), RelKey: relKey, SourceID: sourceID, TargetID: targetID,
		CreatedBy: OptionalTrim(actor.MemberID)})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return false, engine.ErrNotFound
		}
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	if err := engine.AddActivity(ctx, tx, sourceID, actor.MemberID, "relation", relKey, relationTarget{Target: targetID}, nil); err != nil {
		return false, err
	}
	return true, engine.AddActivity(ctx, tx, targetID, actor.MemberID, "relation", relKey+".inverse", relationSource{Source: sourceID}, nil)
}

func Unrelate(ctx context.Context, tx pgx.Tx, actor engine.Actor, relKey, sourceID, targetID string) error {
	n, err := risksql.New(tx).RemoveRelation(ctx, risksql.RemoveRelationParams{Key: relKey, SourceID: sourceID, TargetID: targetID})
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	if err := engine.AddActivity(ctx, tx, sourceID, actor.MemberID, "relation", "removed", nil, relationTarget{Target: targetID}); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, targetID, actor.MemberID, "relation", "removed", nil, relationSource{Source: sourceID})
}

// Ref è un elemento collegato, per le viste del modulo.
type Ref struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	Type     string `json:"type"`
	TypeName string `json:"type_name"`
	State    string `json:"state"`
	StateCat string `json:"state_category"`
	// Critical: applicazione con funzione critica (DORA).
	Critical bool `json:"critical,omitempty"`
}

// TargetsOf: elementi collegati da relKey nel verso indicato (outward: l'elemento è la sorgente), tra quelli che chi
// guarda può vedere.
func TargetsOf(ctx context.Context, tx pgx.Tx, relKey, elementID string, outward bool) ([]Ref, error) {
	return linkedBy(ctx, tx, relKey, elementID, outward, true)
}

// AllTargetsOf: come targetsOf, anche quelli riservati per chi guarda; per i calcoli che non devono dipendere da chi
// li fa, mai per mostrarli.
func AllTargetsOf(ctx context.Context, tx pgx.Tx, relKey, elementID string, outward bool) ([]Ref, error) {
	return linkedBy(ctx, tx, relKey, elementID, outward, false)
}

func linkedBy(ctx context.Context, tx pgx.Tx, relKey, elementID string, outward, visibleOnly bool) ([]Ref, error) {
	q := risksql.New(tx)
	if outward {
		rows, err := q.LinkedFrom(ctx, risksql.LinkedFromParams{ElementID: elementID, RelKey: relKey, VisibleOnly: visibleOnly})
		return Refs(rows, err)
	}
	rows, err := q.LinkedTo(ctx, risksql.LinkedToParams{ElementID: elementID, RelKey: relKey, VisibleOnly: visibleOnly})
	return Refs(rows, err)
}

// ChangeOwner è setOwner per le modifiche: lì un titolare vuoto («—» scelto nel modulo) toglie chi c'era, come da
// «Persone e ruoli». Prima il vuoto era ignorato e la persona restava, senza dirlo.
func ChangeOwner(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role, memberID string) error {
	if strings.TrimSpace(memberID) != "" {
		return SetOwner(ctx, tx, actor, elementID, role, memberID)
	}
	holders, err := risksql.New(tx).RoleHolders(ctx, risksql.RoleHoldersParams{ElementID: elementID, Key: role})
	if err != nil {
		return err
	}
	for _, h := range holders {
		if err := engine.RemoveStakeholder(ctx, tx, actor, elementID, role, h.MemberID, h.GroupID); err != nil {
			return err
		}
	}
	return nil
}

// SetOwner assegna il ruolo (sostituendo il titolare) se memberID non è vuoto.
func SetOwner(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, role, memberID string) error {
	if strings.TrimSpace(memberID) == "" {
		return nil
	}
	return engine.SetStakeholder(ctx, tx, actor, elementID, role, strings.TrimSpace(memberID), "", true)
}

func HolderName(ctx context.Context, tx pgx.Tx, elementID, role string) (id, name *string, err error) {
	row, err := risksql.New(tx).HolderName(ctx, risksql.HolderNameParams{ElementID: elementID, Key: role})
	if err == pgx.ErrNoRows {
		return nil, nil, nil
	}
	return row.MemberID, row.Name, err
}

func ParseDate(field, v string) (*time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return nil, engine.InvalidCode("validation.date_invalid", field, "data non valida (AAAA-MM-GG)")
	}
	return &t, nil
}

func DateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}
