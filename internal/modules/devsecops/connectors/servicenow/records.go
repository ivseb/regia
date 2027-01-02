package servicenow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/servicenow/internal/servicenowsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/sqlval"
)

// Incidenti e change di ServiceNow come li vede Regia. Le funzioni lavorano dentro una
// transazione del tenant aperta dall'API, che controlla i permessi: la lettura per chi vede
// le applicazioni, le decisioni e la proposta per chi può segnalare un incidente.

// IncidentStateLabel è lo stato di un incidente (valori standard della tabella incident).
func IncidentStateLabel(v string) string {
	switch v {
	case "1":
		return "Nuovo"
	case "2":
		return "In corso"
	case "3":
		return "In attesa"
	case "6":
		return "Risolto"
	case "7":
		return "Chiuso"
	case "8":
		return "Annullato"
	}
	return v
}

// ChangeStateLabel è lo stato di una change request (modello di stati da Geneva in poi).
func ChangeStateLabel(v string) string {
	switch v {
	case "-5":
		return "Nuova"
	case "-4":
		return "Valutazione"
	case "-3":
		return "Autorizzazione"
	case "-2":
		return "Pianificata"
	case "-1":
		return "In implementazione"
	case "0":
		return "Revisione"
	case "3":
		return "Chiusa"
	case "4":
		return "Annullata"
	}
	return v
}

// ApprovalLabel è lo stato di approvazione di una change request.
func ApprovalLabel(v string) string {
	switch v {
	case "approved":
		return "Approvata"
	case "rejected":
		return "Rifiutata"
	case "requested":
		return "Approvazione richiesta"
	case "not requested", "not yet requested":
		return "Approvazione non richiesta"
	}
	return v
}

// Ref è un elemento di Regia citato (applicazione, incidente, richiesta).
type Ref struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// Incident è un incidente di ServiceNow letto da Regia.
type Incident struct {
	ID               string     `json:"id"`
	IntegrationID    string     `json:"integration_id"`
	SysID            string     `json:"sys_id"`
	Number           string     `json:"number"`
	Priority         int        `json:"priority"`
	State            string     `json:"state"`
	StateLabel       string     `json:"state_label"`
	OpenedAt         time.Time  `json:"opened_at"`
	ResolvedAt       *time.Time `json:"resolved_at"`
	ShortDescription string     `json:"short_description"`
	URL              string     `json:"url"`
	Service          string     `json:"service"`
	Application      *Ref       `json:"application"`
	DoraStatus       string     `json:"dora_status"` // pending | counted | excluded
	DoraMode         string     `json:"dora_mode"`   // confirm | auto (dall'integrazione)
	Counts           bool       `json:"counts"`      // conta nelle metriche DORA adesso
	RegiaIncident    *Ref       `json:"regia_incident"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// Change è una change request di ServiceNow letta da Regia.
type Change struct {
	ID               string     `json:"id"`
	IntegrationID    string     `json:"integration_id"`
	SysID            string     `json:"sys_id"`
	Number           string     `json:"number"`
	State            string     `json:"state"`
	StateLabel       string     `json:"state_label"`
	Approval         string     `json:"approval"`
	ApprovalLabel    string     `json:"approval_label"`
	Type             string     `json:"type"`
	PlannedStart     *time.Time `json:"planned_start"`
	PlannedEnd       *time.Time `json:"planned_end"`
	ActualStart      *time.Time `json:"actual_start"`
	ActualEnd        *time.Time `json:"actual_end"`
	ShortDescription string     `json:"short_description"`
	URL              string     `json:"url"`
	Service          string     `json:"service"`
	Application      *Ref       `json:"application"`
	RegiaChange      *string    `json:"regia_change"` // numero del change di Regia collegato
	Request          *Ref       `json:"request"`      // richiesta di Regia del change
	UpdatedAt        time.Time  `json:"updated_at"`
}

// IncidentFilter filtra gli incidenti.
type IncidentFilter struct {
	IntegrationID string
	ApplicationID string
	// Proposals: solo quelli senza incidente di Regia e non esclusi (le proposte).
	Proposals bool
	// Excluded: gli incidenti segnati «non rilevante» (stesse condizioni delle proposte, ma esclusi), per ritrovarli e rimetterli in attesa.
	Excluded bool
	Limit    int
	Offset   int
}

// La condizione delle proposte («proposable» in servicenowsql/records.sql e nel conteggio delle integrazioni): l'incidente
// letto può diventare una proposta in «Rischi e incidenti» se non è già un incidente di Regia, non è annullato in
// ServiceNow e il suo servizio è associato a un'applicazione. Le proposte chiedono in più che l'integrazione sia attiva.

// incidentFromRow compone l'incidente dalla riga; ByID e ForUpdate si convertono in IncidentsRow.
func incidentFromRow(r servicenowsql.IncidentsRow) Incident {
	x := Incident{ID: r.ID, IntegrationID: r.IntegrationID, SysID: r.SysID, Number: r.Number, Priority: int(r.Priority), State: r.State,
		StateLabel: IncidentStateLabel(r.State), OpenedAt: r.OpenedAt, ResolvedAt: r.ResolvedAt, ShortDescription: r.ShortDescription, URL: r.Url,
		Service: r.Service, DoraStatus: r.DoraStatus, DoraMode: r.DoraMode, UpdatedAt: r.UpdatedAt}
	if r.AppID != nil {
		x.Application = &Ref{ID: *r.AppID, Key: sqlval.Deref(r.AppKey), Title: sqlval.Deref(r.AppTitle)}
	}
	if r.RegiaID != nil {
		x.RegiaIncident = &Ref{ID: *r.RegiaID, Key: sqlval.Deref(r.RegiaKey), Title: sqlval.Deref(r.RegiaTitle)}
	}
	x.Counts = x.RegiaIncident == nil && x.Application != nil && x.State != "8" &&
		(x.DoraStatus == "counted" || (x.DoraStatus == "pending" && x.DoraMode == DoraAuto))
	return x
}

// Incidents è una pagina degli incidenti, dal più recente, con quanti sono in tutto.
func Incidents(ctx context.Context, tx pgx.Tx, f IncidentFilter) ([]Incident, int, error) {
	p := servicenowsql.IncidentsParams{Proposals: f.Proposals, Excluded: f.Excluded}
	if f.IntegrationID != "" {
		if !validID(f.IntegrationID) {
			return []Incident{}, 0, nil
		}
		p.IntegrationID = &f.IntegrationID
	}
	if f.ApplicationID != "" {
		if !validID(f.ApplicationID) {
			return []Incident{}, 0, nil
		}
		p.ApplicationID = &f.ApplicationID
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	p.RowLimit, p.RowOffset = int32(f.Limit), int32(max(f.Offset, 0))
	q := servicenowsql.New(tx)
	total, err := q.CountIncidents(ctx, servicenowsql.CountIncidentsParams{IntegrationID: p.IntegrationID, ApplicationID: p.ApplicationID,
		Proposals: p.Proposals, Excluded: p.Excluded})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.Incidents(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Incident, 0, len(rows))
	for _, r := range rows {
		out = append(out, incidentFromRow(r))
	}
	return out, int(total), nil
}

func loadIncident(ctx context.Context, tx pgx.Tx, id string, lock bool) (*Incident, error) {
	if !validID(id) {
		return nil, ErrRecordNotFound
	}
	q := servicenowsql.New(tx)
	var row []servicenowsql.IncidentsRow
	if lock {
		locked, err := q.IncidentForUpdate(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, r := range locked {
			row = append(row, servicenowsql.IncidentsRow(r))
		}
	} else {
		found, err := q.IncidentByID(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, r := range found {
			row = append(row, servicenowsql.IncidentsRow(r))
		}
	}
	if len(row) == 0 {
		return nil, ErrRecordNotFound
	}
	x := incidentFromRow(row[0])
	return &x, nil
}

func auditActor(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "servicenow_incident", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// DecideIncident registra se un incidente conta nelle metriche DORA: counted (conta),
// excluded (non rilevante) o pending (torna in attesa).
func DecideIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, status string) (*Incident, error) {
	switch status {
	case "counted", "excluded", "pending":
	default:
		return nil, invalid("status", "ammessi counted (conta nelle DORA), excluded (non rilevante) e pending (da decidere)")
	}
	cur, err := loadIncident(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if err := servicenowsql.New(tx).DecideIncident(ctx, servicenowsql.DecideIncidentParams{ID: id, Status: status, DecidedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := auditActor(ctx, tx, actor, "devsecops.servicenow.incident_decide", id, struct {
		Number   string `json:"number"`
		Status   string `json:"status"`
		Previous string `json:"previous"`
	}{cur.Number, status, cur.DoraStatus}); err != nil {
		return nil, err
	}
	return loadIncident(ctx, tx, id, false)
}

// Proposal è un incidente di Regia precompilato da un incidente di ServiceNow: lo
// conferma (e lo classifica DORA/NIS2) una persona. Mai creato in automatico.
type Proposal struct {
	Source      Incident `json:"source"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	DetectedAt  string   `json:"detected_at"`
	ResolvedAt  *string  `json:"resolved_at"`
	Impacted    []string `json:"impacted"` // id delle applicazioni
}

// ProposalFor prepara la proposta di incidente di Regia.
func ProposalFor(ctx context.Context, tx pgx.Tx, id string) (*Proposal, error) {
	x, err := loadIncident(ctx, tx, id, false)
	if err != nil {
		return nil, err
	}
	if x.RegiaIncident != nil {
		return nil, &Error{Status: 409, Code: "servicenow.incident_linked", Msg: "questo incidente di ServiceNow è già collegato all'incidente " + x.RegiaIncident.Key}
	}
	title := x.ShortDescription
	if title == "" {
		title = "Incidente " + x.Number
	}
	p := &Proposal{Source: *x, Title: clip.Runes(title, 200), DetectedAt: x.OpenedAt.UTC().Format(time.RFC3339), Impacted: []string{}}
	if x.ResolvedAt != nil {
		r := x.ResolvedAt.UTC().Format(time.RFC3339)
		p.ResolvedAt = &r
	}
	if x.Application != nil {
		p.Impacted = append(p.Impacted, x.Application.ID)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Da ServiceNow: %s, priorità %d, stato «%s».\n", x.Number, x.Priority, x.StateLabel)
	if x.Service != "" {
		fmt.Fprintf(&b, "Servizio: %s.\n", x.Service)
	}
	fmt.Fprintf(&b, "Record: %s", x.URL)
	p.Description = b.String()
	return p, nil
}

// LinkRegiaIncident collega l'incidente di ServiceNow all'incidente di Regia nato dalla
// proposta (o già esistente): da qui in poi conta una volta sola, tramite quello di Regia.
func LinkRegiaIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, regiaIncidentID string) (*Incident, error) {
	cur, err := loadIncident(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if cur.RegiaIncident != nil && cur.RegiaIncident.ID != regiaIncidentID {
		return nil, &Error{Status: 409, Code: "servicenow.incident_linked", Msg: "questo incidente di ServiceNow è già collegato all'incidente " + cur.RegiaIncident.Key}
	}
	q := servicenowsql.New(tx)
	ok, err := q.RegiaIncidentExists(ctx, regiaIncidentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, invalid("incident", "incidente di Regia inesistente")
	}
	if err := q.LinkIncident(ctx, servicenowsql.LinkIncidentParams{ID: id, RegiaIncidentID: &regiaIncidentID, DecidedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := auditActor(ctx, tx, actor, "devsecops.servicenow.incident_link", id, struct {
		Number   string `json:"number"`
		Incident string `json:"incident"`
	}{cur.Number, regiaIncidentID}); err != nil {
		return nil, err
	}
	return loadIncident(ctx, tx, id, false)
}

// ChangeFilter filtra le change.
type ChangeFilter struct {
	IntegrationID string
	ApplicationID string
	Limit         int
	Offset        int
}

// changeFromRow compone la change dalla riga; ChangesByNumber si converte in ChangesRow.
func changeFromRow(r servicenowsql.ChangesRow) Change {
	x := Change{ID: r.ID, IntegrationID: r.IntegrationID, SysID: r.SysID, Number: r.Number, State: r.State, Approval: r.Approval, Type: r.Type,
		PlannedStart: r.PlannedStart, PlannedEnd: r.PlannedEnd, ActualStart: r.ActualStart, ActualEnd: r.ActualEnd,
		ShortDescription: r.ShortDescription, URL: r.Url, Service: r.Service, RegiaChange: r.RegiaChange, UpdatedAt: r.UpdatedAt}
	x.StateLabel, x.ApprovalLabel = ChangeStateLabel(x.State), ApprovalLabel(x.Approval)
	if r.AppID != nil {
		x.Application = &Ref{ID: *r.AppID, Key: sqlval.Deref(r.AppKey), Title: sqlval.Deref(r.AppTitle)}
	}
	if r.ReqID != nil {
		x.Request = &Ref{ID: *r.ReqID, Key: sqlval.Deref(r.ReqKey), Title: sqlval.Deref(r.ReqTitle)}
	}
	return x
}

// Changes è una pagina delle change, dalla più recente, con quante sono in tutto.
func Changes(ctx context.Context, tx pgx.Tx, f ChangeFilter) ([]Change, int, error) {
	p := servicenowsql.ChangesParams{}
	if f.IntegrationID != "" {
		if !validID(f.IntegrationID) {
			return []Change{}, 0, nil
		}
		p.IntegrationID = &f.IntegrationID
	}
	if f.ApplicationID != "" {
		if !validID(f.ApplicationID) {
			return []Change{}, 0, nil
		}
		p.ApplicationID = &f.ApplicationID
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	p.RowLimit, p.RowOffset = int32(f.Limit), int32(max(f.Offset, 0))
	q := servicenowsql.New(tx)
	total, err := q.CountChanges(ctx, servicenowsql.CountChangesParams{IntegrationID: p.IntegrationID, ApplicationID: p.ApplicationID})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.Changes(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Change, 0, len(rows))
	for _, r := range rows {
		out = append(out, changeFromRow(r))
	}
	return out, int(total), nil
}
