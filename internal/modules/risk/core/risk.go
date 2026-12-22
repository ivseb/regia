package core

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

// AcceptanceRefs sono gli stadi del processo dei rischi che l'azione di accettazione ammette.
var AcceptanceRefs = []string{"submitted", "accepted", "reopened"}

// IncidentRefs sono gli stadi del processo degli incidenti che l'azione dell'incidente ammette.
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

// CheckIn rifiuta le azioni di processo il cui stadio non è fra quelli ammessi.
func CheckIn(allowed []string, what string) engine.ActionCheck {
	return func(_ context.Context, _ pgx.Tx, a engine.Action) ([]string, error) {
		if !slices.Contains(allowed, a.Ref) {
			return []string{fmt.Sprintf("%s %q non ammesso (%s)", what, a.Ref, strings.Join(allowed, ", "))}, nil
		}
		return nil, nil
	}
}

// NowUTC è l'ora corrente in UTC secondo l'orologio del servizio.
func (s *Service) NowUTC() time.Time { return s.Now().UTC() }

// Today è la data di oggi secondo l'orologio del servizio, senza ora.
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

// RequireRead chiede il permesso di leggere i rischi.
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

// RequireAdmin chiede il permesso di amministrare il modulo.
func RequireAdmin(actor engine.Actor) error {
	if !actor.Has(PermAdmin) {
		return engine.ErrForbidden
	}
	return nil
}

// RequireIncident chiede il permesso di gestire gli incidenti.
func RequireIncident(actor engine.Actor) error {
	if !actor.Has(PermIncident) {
		return engine.ErrForbidden
	}
	return nil
}

// Audited scrive nel registro di audit un evento con il payload a mappa.
func Audited(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entity, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload})
}

// TypeExists dice se il tipo di elemento è definito nell'organizzazione.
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

// Unrelate toglie una relazione fra due elementi, se c'è.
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

// HolderName dà identificativo e nome di chi ha un ruolo su un elemento.
func HolderName(ctx context.Context, tx pgx.Tx, elementID, role string) (id, name *string, err error) {
	row, err := risksql.New(tx).HolderName(ctx, risksql.HolderNameParams{ElementID: elementID, Key: role})
	if err == pgx.ErrNoRows {
		return nil, nil, nil
	}
	return row.MemberID, row.Name, err
}

// ParseDate legge una data AAAA-MM-GG; il campo serve al messaggio d'errore.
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

// DateStr formatta una data come testo, se c'è.
func DateStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}
