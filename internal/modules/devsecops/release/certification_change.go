package release

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/sqlval"
)

// Il fascicolo del change: la sezione «Change» della certificazione e la scheda del change.
// Si legge da tabelle generiche (elementi, approvazioni, sedute, condizioni, verifiche): il modulo dei
// change non serve, quindi la certificazione non lo importa. Un change dell'anagrafica senza elemento
// (le certificazioni di prima) non ha fascicolo: la sezione manca e il documento resta com'era.

// ChangeFile è il fascicolo di un change con elemento.
type ChangeFile struct {
	Key           string              `json:"key"`
	Title         string              `json:"title"`
	State         string              `json:"state"`
	Class         string              `json:"class,omitempty"`
	Impact        string              `json:"impact,omitempty"`
	Exposure      string              `json:"exposure,omitempty"`
	Risk          string              `json:"risk,omitempty"`
	Model         string              `json:"model,omitempty"`
	WindowStart   string              `json:"window_start,omitempty"`
	WindowEnd     string              `json:"window_end,omitempty"`
	Rollback      string              `json:"rollback,omitempty"`
	ObserveDays   *int                `json:"observation_days,omitempty"`
	Outcome       string              `json:"outcome,omitempty"`
	ChangeManager string              `json:"change_manager,omitempty"`
	AppOwner      string              `json:"application_owner,omitempty"`
	OpsOwner      string              `json:"operations_owner,omitempty"`
	Authorization *ChangeFileAuth     `json:"authorization,omitempty"`
	Decisions     []ChangeFileRequest `json:"decisions"`
	Meetings      []ChangeFileMeeting `json:"meetings"`
	Conditions    []ChangeFileCond    `json:"conditions"`
	Verifications []ChangeFileCheck   `json:"verifications"`
	RolledBack    bool                `json:"rolled_back"`
	HandedOver    *ChangeFileHandover `json:"handover,omitempty"`
}

// ChangeFileAuth: chi ha autorizzato il change, per quale via e quando. Ref è il modello standard
// (la sua chiave) o la richiesta di approvazione o la seduta («approvazione:…», «seduta:…»).
type ChangeFileAuth struct {
	Via     string     `json:"via"`
	ViaText string     `json:"via_text"`
	By      string     `json:"by,omitempty"`
	At      *time.Time `json:"at"`
	Ref     string     `json:"ref,omitempty"`
}

// ChangeFileRequest è una richiesta di autorizzazione con le decisioni dei suoi passi.
type ChangeFileRequest struct {
	Stage       string           `json:"stage"`
	Status      string           `json:"status"`
	RequestedBy string           `json:"requested_by,omitempty"`
	RequestedAt time.Time        `json:"requested_at"`
	ClosedAt    *time.Time       `json:"closed_at,omitempty"`
	Steps       []ChangeFileStep `json:"steps"`
}

// ChangeFileStep è la decisione di un passo: chi (ruolo, persona o organo), l'esito, in seduta o in linea.
type ChangeFileStep struct {
	Approver   string     `json:"approver"`
	Decision   string     `json:"decision"`
	DecidedBy  string     `json:"decided_by,omitempty"`
	DecidedAt  *time.Time `json:"decided_at,omitempty"`
	Comment    string     `json:"comment,omitempty"`
	Conditions string     `json:"conditions,omitempty"`
	MeetingAt  *time.Time `json:"meeting_at,omitempty"`
}

// ChangeFileMeeting è la voce del change nell'ordine del giorno di una seduta, con l'esito.
type ChangeFileMeeting struct {
	Body       string    `json:"body"`
	At         time.Time `json:"at"`
	Outcome    string    `json:"outcome,omitempty"`
	Note       string    `json:"note,omitempty"`
	Conditions string    `json:"conditions,omitempty"`
}

// ChangeFileCond è una condizione dell'approvazione e il suo stato (open o met).
type ChangeFileCond struct {
	Text   string     `json:"text"`
	Owner  string     `json:"owner,omitempty"`
	Due    *string    `json:"due,omitempty"`
	Status string     `json:"status"`
	MetAt  *time.Time `json:"met_at,omitempty"`
}

// ChangeFileCheck è una verifica dopo il rilascio.
type ChangeFileCheck struct {
	Item    string     `json:"item"`
	Outcome string     `json:"outcome"`
	Note    string     `json:"note,omitempty"`
	By      string     `json:"by,omitempty"`
	At      *time.Time `json:"at,omitempty"`
}

// ChangeFileHandover: chi ha preso in carico il change e quando.
type ChangeFileHandover struct {
	By string    `json:"by,omitempty"`
	At time.Time `json:"at"`
}

// changeViaText dice la via dell'autorizzazione in una frase per non tecnici.
func changeViaText(via, ref string) string {
	switch via {
	case plan.ChangeViaStandard:
		if ref != "" {
			return "modello standard " + ref
		}
		return "modello standard"
	case plan.ChangeViaOwner:
		if ref == "amministratore" {
			return "amministratore d’ufficio"
		}
		return "responsabile dell'applicazione"
	case plan.ChangeViaCAB:
		return "CAB"
	case plan.ChangeViaRestrictedCAB:
		return "CAB ristretto"
	case plan.ChangeViaExternal:
		return "sistema esterno"
	}
	return via
}

// LoadChangeFile legge il fascicolo del change di un elemento; nil se l'elemento non è un change dell'anagrafica.
func LoadChangeFile(ctx context.Context, tx pgx.Tx, changeID string) (*ChangeFile, error) {
	q := releasesql.New(tx)
	elementID, err := q.ChangeElementID(ctx, changeID)
	if err != nil || elementID == nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	f := &ChangeFile{Decisions: []ChangeFileRequest{}, Meetings: []ChangeFileMeeting{}, Conditions: []ChangeFileCond{}, Verifications: []ChangeFileCheck{}}
	if err := loadChangeFileCard(ctx, q, *elementID, f); err != nil {
		return nil, err
	}
	if err := loadChangeFileRoles(ctx, q, *elementID, f); err != nil {
		return nil, err
	}
	auth, err := q.ChangeFileAuthorization(ctx, changeID)
	if err != nil {
		return nil, err
	}
	if auth.AuthorizedAt != nil {
		f.Authorization = &ChangeFileAuth{Via: auth.Via, ViaText: changeViaText(auth.Via, auth.Ref), By: auth.AuthorizedBy, At: auth.AuthorizedAt, Ref: auth.Ref}
	}
	if err := loadChangeFileRequests(ctx, q, *elementID, f); err != nil {
		return nil, err
	}
	meetings, err := q.ChangeFileMeetings(ctx, *elementID)
	if err != nil {
		return nil, err
	}
	f.Meetings = make([]ChangeFileMeeting, len(meetings))
	for i, m := range meetings {
		f.Meetings[i] = ChangeFileMeeting{Body: m.Name, At: m.ScheduledAt, Outcome: m.Outcome, Note: m.Note, Conditions: m.Conditions}
	}
	checks, err := q.ChangeFileVerifications(ctx, changeID)
	if err != nil {
		return nil, err
	}
	f.Verifications = make([]ChangeFileCheck, len(checks))
	for i, v := range checks {
		f.Verifications[i] = ChangeFileCheck{Item: v.Item, Outcome: v.Outcome, Note: v.Note, By: v.DecidedBy, At: v.DecidedAt}
	}
	// Consegna all'esercizio: l'ultimo passaggio in quella fase.
	handover, err := q.ChangeFileHandover(ctx, *elementID)
	switch {
	case err == nil:
		f.HandedOver = &ChangeFileHandover{By: handover.HandedBy, At: handover.CreatedAt.UTC()}
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}
	return f, nil
}

// loadChangeFileCard legge la scheda dell'elemento: stato, classificazione, finestra e rollback.
func loadChangeFileCard(ctx context.Context, q *releasesql.Queries, elementID string, f *ChangeFile) error {
	card, err := q.ChangeFileCard(ctx, elementID)
	if err != nil {
		return err
	}
	f.Key, f.Title, f.State, f.Class, f.Impact, f.Exposure, f.Risk, f.Model = card.Ref, card.Title, card.State, card.Class, card.Impact, card.Exposure, card.Risk, card.Model
	f.WindowStart, f.WindowEnd, f.Rollback, f.Outcome = card.WindowStart, card.WindowEnd, card.Rollback, card.Outcome
	if card.ObservationDays != nil {
		days := int(*card.ObservationDays)
		f.ObserveDays = &days
	}
	f.RolledBack = f.State == "Rollback eseguito"
	return nil
}

// loadChangeFileRoles legge chi ricopre i ruoli del change.
func loadChangeFileRoles(ctx context.Context, q *releasesql.Queries, elementID string, f *ChangeFile) error {
	roles, err := q.ChangeFileRoles(ctx, elementID)
	if err != nil {
		return err
	}
	for _, r := range roles {
		switch sqlval.Deref(r.Key) {
		case "change_manager":
			f.ChangeManager = r.Holders
		case "application_owner":
			f.AppOwner = r.Holders
		case "operations_owner":
			f.OpsOwner = r.Holders
		}
	}
	return nil
}

// loadChangeFileRequests legge le richieste di autorizzazione con le decisioni dei passi e le condizioni.
func loadChangeFileRequests(ctx context.Context, q *releasesql.Queries, elementID string, f *ChangeFile) error {
	reqs, err := q.ChangeFileRequests(ctx, elementID)
	if err != nil {
		return err
	}
	for _, rq := range reqs {
		req := ChangeFileRequest{Stage: rq.Stage, Status: rq.Status, RequestedBy: rq.RequestedBy, RequestedAt: rq.RequestedAt, ClosedAt: rq.ClosedAt}
		steps, err := q.ChangeFileSteps(ctx, rq.RqID)
		if err != nil {
			return err
		}
		req.Steps = make([]ChangeFileStep, len(steps))
		for i, st := range steps {
			req.Steps[i] = ChangeFileStep{Approver: st.Approver, Decision: st.Decision, DecidedBy: st.DecidedBy, DecidedAt: st.DecidedAt, Comment: st.Comment,
				Conditions: st.Conditions, MeetingAt: st.ScheduledAt}
		}
		f.Decisions = append(f.Decisions, req)
		conds, err := q.ChangeFileConditions(ctx, rq.RqID)
		if err != nil {
			return err
		}
		for _, c := range conds {
			f.Conditions = append(f.Conditions, ChangeFileCond{Text: c.Text, Owner: c.Owner, Due: c.Due, Status: c.Status, MetAt: c.MetAt})
		}
	}
	return nil
}
