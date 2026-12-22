package knowledge

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Conferma di lettura dei documenti controllati. Una campagna dice chi deve leggere
// (persone, gruppi, ruoli), entro quando e quale versione: ogni persona conferma con «Ho letto
// e compreso» e la conferma ricorda versione, persona e momento (evidenza per l'audit, non si
// modifica). La campagna ha promemoria prima della scadenza e dopo, un sollecito manuale e,
// se si vuole, si riapre da sola quando una versione nuova viene approvata.

const (
	campaignActive = "active"
	campaignClosed = "closed"

	// manualRemindGap: intervallo minimo tra due solleciti manuali.
	manualRemindGap = 12 * time.Hour
	// overdueEvery: giorni tra due promemoria di una campagna scaduta.
	overdueEvery = 7
	// maxAudience: voci del pubblico (persone, gruppi e ruoli) di una campagna.
	maxAudience = 100
	// maxCampaignsPerPage: campagne per pagina (le chiuse contano).
	maxCampaignsPerPage = 50
)

// AudienceRef è una voce del pubblico: una persona, un gruppo o un ruolo.
type AudienceRef struct {
	Kind string `json:"kind"` // member | group | role
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// Reader è lo stato di lettura di una persona.
type Reader struct {
	MemberID         string     `json:"member_id"`
	Name             string     `json:"name"`
	State            string     `json:"state"` // confirmed | pending | outdated
	ConfirmedVersion *int       `json:"confirmed_version"`
	ConfirmedAt      *time.Time `json:"confirmed_at"`
}

// Campaign è una campagna di lettura con i suoi numeri.
type Campaign struct {
	ID               string        `json:"id"`
	Name             string        `json:"name"`
	Version          int           `json:"version"`
	DueDate          *string       `json:"due_date"`
	Status           string        `json:"status"`
	ReopenOnApproval bool          `json:"reopen_on_approval"`
	RenewDays        int           `json:"renew_days"`
	RemindDays       int           `json:"remind_days"`
	CreatedBy        string        `json:"created_by"`
	CreatedAt        time.Time     `json:"created_at"`
	ClosedAt         *time.Time    `json:"closed_at"`
	RemindedAt       *time.Time    `json:"reminded_at"`
	Audience         []AudienceRef `json:"audience"`
	Total            int           `json:"total"`
	Confirmed        int           `json:"confirmed"`
	Overdue          bool          `json:"overdue"`
	Complete         bool          `json:"complete"`
	MyState          string        `json:"my_state"` // vuoto se non sei nel pubblico
	People           []Reader      `json:"people"`   // solo per chi gestisce la campagna
}

// Readings sono le campagne di una pagina.
type Readings struct {
	Items           []Campaign `json:"items"`
	CanManage       bool       `json:"can_manage"`
	Version         int        `json:"version"`          // versione corrente della pagina
	ApprovedVersion *int       `json:"approved_version"` // versione approvata in vigore
}

// ReadingInput crea o modifica una campagna.
type ReadingInput struct {
	Name             string        `json:"name"`
	Version          int           `json:"version"`
	DueDate          *string       `json:"due_date"` // "" toglie la scadenza
	Audience         []AudienceRef `json:"audience"`
	ReopenOnApproval *bool         `json:"reopen_on_approval"`
	RenewDays        *int          `json:"renew_days"`
	RemindDays       *int          `json:"remind_days"`
	Status           string        `json:"status"` // active | closed (solo in modifica)
}

// AudiencePreview è chi riceverebbe la richiesta e chi resta fuori perché non legge lo spazio.
type AudiencePreview struct {
	People   []Person `json:"people"`
	Excluded []Person `json:"excluded"`
}

func (s *Service) canManageReadings(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, sp *Space) (bool, error) {
	if sp.Rights.Manage {
		return true, nil
	}
	return engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleApprover})
}

// Readings elenca le campagne della pagina; chi le gestisce vede anche lo stato di ogni persona.
func (s *Service) Readings(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Readings, error) {
	el, sp, k, err := s.loadPage(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	return s.readingsView(ctx, tx, actor, el, sp, k)
}

func (s *Service) readingsView(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, sp *Space, k *kbRow) (*Readings, error) {
	manage, err := s.canManageReadings(ctx, tx, actor, el, sp)
	if err != nil {
		return nil, err
	}
	out := &Readings{Items: []Campaign{}, CanManage: manage, Version: k.version, ApprovedVersion: k.approvedVersion}
	rows, err := knowledgesql.New(tx).ListCampaigns(ctx, knowledgesql.ListCampaignsParams{PageID: el.ID, MaxRows: maxCampaignsPerPage})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Items = append(out.Items, campaignOf(r))
	}
	for i := range out.Items {
		c := &out.Items[i]
		if c.Audience, err = audienceOf(ctx, tx, c.ID); err != nil {
			return nil, err
		}
		people, err := readersOf(ctx, tx, c.ID, c.Version)
		if err != nil {
			return nil, err
		}
		for _, p := range people {
			if p.MemberID == actor.MemberID {
				c.MyState = p.State
			}
		}
		if manage {
			c.People = people
		}
	}
	return out, nil
}

// campaignOf compone la campagna dalla riga letta; pubblico e persone si aggiungono dopo.
func campaignOf(r knowledgesql.ListCampaignsRow) Campaign {
	c := Campaign{ID: r.ID, Name: r.Name, Version: int(r.Version), Status: r.Status, ReopenOnApproval: r.ReopenOnApproval,
		RenewDays: int(r.RenewDays), RemindDays: int(r.RemindDays), CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, ClosedAt: r.ClosedAt,
		RemindedAt: r.RemindedAt, Total: int(r.Total), Confirmed: int(r.Confirmed), Audience: []AudienceRef{}, People: []Reader{}}
	if r.DueDate != nil {
		d := r.DueDate.Format(time.DateOnly)
		c.DueDate = &d
	}
	c.Complete = c.Total > 0 && c.Confirmed >= c.Total
	c.Overdue = c.Status == campaignActive && r.Late && !c.Complete
	return c
}

func audienceOf(ctx context.Context, tx pgx.Tx, campaignID string) ([]AudienceRef, error) {
	rows, err := knowledgesql.New(tx).CampaignAudience(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]AudienceRef, len(rows))
	for i, r := range rows {
		out[i] = AudienceRef(r)
	}
	return out, nil
}

// readersOf: ogni persona del pubblico con lo stato rispetto alla versione da leggere.
func readersOf(ctx context.Context, tx pgx.Tx, campaignID string, version int) ([]Reader, error) {
	rows, err := knowledgesql.New(tx).CampaignReaders(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]Reader, len(rows))
	for i, row := range rows {
		r := Reader{MemberID: row.MemberID, Name: row.Name, ConfirmedVersion: optInt(row.ConfirmedVersion), ConfirmedAt: row.ConfirmedAt}
		switch {
		case r.ConfirmedVersion != nil && *r.ConfirmedVersion >= version:
			r.State = "confirmed"
		case r.ConfirmedVersion != nil:
			r.State = "outdated"
		default:
			r.State = "pending"
		}
		out[i] = r
	}
	return out, nil
}

// resolveAudience trasforma persone, gruppi e ruoli nelle persone attive; chi non può leggere
// lo spazio (e quindi non potrebbe confermare) finisce tra gli esclusi.
func resolveAudience(ctx context.Context, tx pgx.Tx, spaceID string, aud []AudienceRef) (*AudiencePreview, error) {
	out := &AudiencePreview{People: []Person{}, Excluded: []Person{}}
	if len(aud) == 0 {
		return out, nil
	}
	kinds := make([]string, 0, len(aud))
	ids := make([]string, 0, len(aud))
	for _, a := range aud {
		if !slices.Contains([]string{"member", "group", "role"}, a.Kind) || !uuidRe.MatchString(a.ID) {
			return nil, engine.InvalidValue("audience", "voce del pubblico non valida")
		}
		kinds, ids = append(kinds, a.Kind), append(ids, a.ID)
	}
	all, err := knowledgesql.New(tx).ResolveAudience(ctx, knowledgesql.ResolveAudienceParams{SpaceID: spaceID, Kinds: kinds, RefIds: ids})
	if err != nil {
		return nil, err
	}
	for _, r := range all {
		p := Person(r)
		ok, err := memberCanRead(ctx, tx, spaceID, p.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			out.People = append(out.People, p)
		} else {
			out.Excluded = append(out.Excluded, p)
		}
	}
	return out, nil
}

// PreviewAudience mostra chi riceverebbe la richiesta, prima di crearla.
func (s *Service) PreviewAudience(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, aud []AudienceRef) (*AudiencePreview, error) {
	el, sp, _, err := s.loadPage(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canManageReadings(ctx, tx, actor, el, sp); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	return resolveAudience(ctx, tx, sp.ID, aud)
}

// syncTargets allinea le persone della campagna al pubblico. Restituisce le nuove.
func syncTargets(ctx context.Context, tx pgx.Tx, campaignID, spaceID string) ([]string, error) {
	aud, err := audienceOf(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	res, err := resolveAudience(ctx, tx, spaceID, aud)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(res.People))
	for _, p := range res.People {
		ids = append(ids, p.ID)
	}
	q := knowledgesql.New(tx)
	added, err := q.AddCampaignTargets(ctx, knowledgesql.AddCampaignTargetsParams{CampaignID: campaignID, MemberIds: ids})
	if err != nil {
		return nil, err
	}
	if err := q.DeleteCampaignTargetsNotIn(ctx, knowledgesql.DeleteCampaignTargetsNotInParams{CampaignID: campaignID, MemberIds: ids}); err != nil {
		return nil, err
	}
	return added, nil
}

func replaceAudience(ctx context.Context, tx pgx.Tx, campaignID string, aud []AudienceRef) error {
	q := knowledgesql.New(tx)
	if err := q.ClearCampaignAudience(ctx, campaignID); err != nil {
		return err
	}
	for _, a := range aud {
		if err := q.AddCampaignAudience(ctx, knowledgesql.AddCampaignAudienceParams{CampaignID: campaignID, Kind: a.Kind, RefID: a.ID}); err != nil {
			return err
		}
	}
	return nil
}

// parseDue legge la scadenza indicata: set dice se va scritta (vuota = toglierla).
func parseDue(p *string) (due *time.Time, set bool, err error) {
	if p == nil {
		return nil, false, nil
	}
	if strings.TrimSpace(*p) == "" {
		return nil, true, nil
	}
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(*p))
	if err != nil {
		return nil, false, engine.DateInvalid("due_date", "data non valida (usa AAAA-MM-GG)")
	}
	return &d, true, nil
}

func validateReadingKnobs(in ReadingInput) error {
	if in.RenewDays != nil && (*in.RenewDays < 1 || *in.RenewDays > 180) {
		return engine.OutOfRange("renew_days", 1, 180, "tra 1 e 180 giorni")
	}
	if in.RemindDays != nil && (*in.RemindDays < 0 || *in.RemindDays > 30) {
		return engine.OutOfRange("remind_days", 0, 30, "tra 0 e 30 giorni")
	}
	if len(in.Audience) > maxAudience {
		return engine.InvalidParams("validation.knowledge.audience_too_many", "audience", map[string]any{"max": maxAudience}, "troppe voci (massimo %d)", maxAudience)
	}
	return nil
}

// checkNewReading valida i parametri della campagna e restituisce versione, scadenza e nome da usare.
func checkNewReading(in ReadingInput, el *engine.Element, k *kbRow) (int, *time.Time, string, error) {
	if err := validateReadingKnobs(in); err != nil {
		return 0, nil, "", err
	}
	version := in.Version
	if version == 0 {
		if k.approvedVersion == nil {
			return 0, nil, "", engine.Required("version", "scegli la versione da leggere (nessuna è ancora approvata)")
		}
		version = *k.approvedVersion
	}
	if version < 1 || version > k.version {
		return 0, nil, "", engine.NotFound("version", "", "la versione %d non esiste", version)
	}
	due, _, err := parseDue(in.DueDate)
	if err != nil {
		return 0, nil, "", err
	}
	if due != nil && due.Format(time.DateOnly) < time.Now().Format(time.DateOnly) {
		return 0, nil, "", engine.InvalidCode("validation.knowledge.reading_due_past", "due_date", "la scadenza è già passata")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = fmt.Sprintf("Lettura di %s v%d", el.Title, version)
	}
	if utf8.RuneCountInString(name) > 200 {
		return 0, nil, "", engine.TooLong("name", 200, "nome troppo lungo (massimo 200 caratteri)")
	}
	if len(in.Audience) == 0 {
		return 0, nil, "", engine.Required("audience", "indica chi deve leggere: persone, gruppi o ruoli")
	}
	return version, due, name, nil
}

// readingDefaults applica i valori di serie ai parametri non indicati: riapertura all'approvazione, rinnovo e promemoria.
func readingDefaults(in ReadingInput) (bool, int, int) {
	reopen, renew, remind := true, 14, 3
	if in.ReopenOnApproval != nil {
		reopen = *in.ReopenOnApproval
	}
	if in.RenewDays != nil {
		renew = *in.RenewDays
	}
	if in.RemindDays != nil {
		remind = *in.RemindDays
	}
	return reopen, renew, remind
}

// CreateReading apre una campagna di lettura su un documento controllato.
func (s *Service) CreateReading(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ReadingInput) (*Readings, error) {
	el, sp, k, err := s.loadPage(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canManageReadings(ctx, tx, actor, el, sp); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	if !k.controlled {
		return nil, engine.InvalidCode("validation.knowledge.reading_not_controlled", "page", "la conferma di lettura è per i documenti controllati")
	}
	version, due, name, err := checkNewReading(in, el, k)
	if err != nil {
		return nil, err
	}
	q := knowledgesql.New(tx)
	n, err := q.CountCampaigns(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	if n >= maxCampaignsPerPage {
		return nil, engine.InvalidParams("validation.knowledge.campaigns_limit", "page", map[string]any{"max": maxCampaignsPerPage}, "troppe campagne su questa pagina (massimo %d)", maxCampaignsPerPage)
	}
	res, err := resolveAudience(ctx, tx, sp.ID, in.Audience)
	if err != nil {
		return nil, err
	}
	if len(res.People) == 0 {
		return nil, engine.InvalidCode("validation.knowledge.audience_cannot_read", "audience", "il pubblico scelto non contiene persone che possano leggere lo spazio")
	}
	reopen, renew, remind := readingDefaults(in)
	id := db.NewID()
	if err := q.InsertCampaign(ctx, knowledgesql.InsertCampaignParams{ID: id, PageID: el.ID, Name: name, Version: int32(version), DueDate: due,
		ReopenOnApproval: reopen, RenewDays: int32(renew), RemindDays: int32(remind), CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := replaceAudience(ctx, tx, id, in.Audience); err != nil {
		return nil, err
	}
	added, err := syncTargets(ctx, tx, id, sp.ID)
	if err != nil {
		return nil, err
	}
	if err := recordReadingOpened(ctx, tx, actor, el.ID, id, name, version, due, added); err != nil {
		return nil, err
	}
	return s.readingsView(ctx, tx, actor, el, sp, k)
}

// recordReadingOpened scrive registro e storia della campagna aperta e avvisa chi deve leggere.
func recordReadingOpened(ctx context.Context, tx pgx.Tx, actor engine.Actor, pageID, campaignID, name string, version int, due *time.Time, added []string) error {
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.create", EntityType: TypePage, EntityID: pageID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		CampaignID string `json:"campaign_id"`
		Version    int    `json:"version"`
		People     int    `json:"people"`
	}{campaignID, version, len(added)}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, pageID, actor.MemberID, "page", "reading_opened", readingActivity{name, version}, nil); err != nil {
		return err
	}
	return emitReading(ctx, tx, pageID, actor.MemberID, added, "reading_requested", name, version, dueText(due))
}

// readingActivity è il dettaglio nella storia della pagina di una campagna aperta o confermata.
type readingActivity struct {
	Campaign string `json:"campaign"`
	Version  int    `json:"version"`
}

// readingNotice è il contenuto delle notifiche di una campagna; la scadenza manca se la campagna non ne ha.
type readingNotice struct {
	Event   string `json:"event"`
	Version int    `json:"version"`
	Name    string `json:"name"`
	Due     string `json:"due,omitempty"`
}

// dueText scrive la scadenza come testo, vuoto se non c'è.
func dueText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

func emitReading(ctx context.Context, tx pgx.Tx, pageID, actorID string, members []string, event, name string, version int, due string) error {
	if len(members) == 0 {
		return nil
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindDocument, ElementID: pageID, ActorID: actorID, Members: members},
		readingNotice{event, version, name, due})
	return err
}

type campaignRow struct {
	id, pageID, name, status string
	version                  int
	due                      *time.Time
	reopen                   bool
}

func loadCampaign(ctx context.Context, tx pgx.Tx, campaignID string) (*campaignRow, error) {
	if !uuidRe.MatchString(campaignID) {
		return nil, engine.ErrNotFound
	}
	r, err := knowledgesql.New(tx).LockCampaign(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return &campaignRow{id: r.ID, pageID: r.PageID, name: r.Name, status: r.Status, version: int(r.Version), due: r.DueDate, reopen: r.ReopenOnApproval}, err
}

// UpdateReading cambia nome, scadenza, pubblico, versione e opzioni di una campagna, o la
// chiude e la riapre. Le persone aggiunte ricevono la richiesta.
func (s *Service) UpdateReading(ctx context.Context, tx pgx.Tx, actor engine.Actor, campaignID string, in ReadingInput) (*Readings, error) {
	c, err := loadCampaign(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	el, sp, k, err := s.loadPage(ctx, tx, actor, c.pageID, true)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canManageReadings(ctx, tx, actor, el, sp); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	if err := validateReadingKnobs(in); err != nil {
		return nil, err
	}
	q := knowledgesql.New(tx)
	changed, err := updateCampaignFields(ctx, q, c, in, k)
	if err != nil {
		return nil, err
	}
	var added []string
	if in.Audience != nil {
		if added, err = changeAudience(ctx, tx, c.id, sp.ID, in.Audience); err != nil {
			return nil, err
		}
		changed = append(changed, "audience")
	}
	statusChange, err := changeCampaignStatus(ctx, q, c, in.Status)
	if err != nil {
		return nil, err
	}
	if statusChange != "" {
		changed = append(changed, statusChange)
	}
	if len(changed) > 0 {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.update", EntityType: TypePage, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			CampaignID string   `json:"campaign_id"`
			Changed    []string `json:"changed"`
		}{c.id, changed}); err != nil {
			return nil, err
		}
	}
	if len(added) > 0 {
		if err := emitReading(ctx, tx, el.ID, actor.MemberID, added, "reading_requested", c.name, c.version, dueText(c.due)); err != nil {
			return nil, err
		}
	}
	return s.readingsView(ctx, tx, actor, el, sp, k)
}

// updateCampaignFields scrive nome, scadenza, versione e opzioni indicati e restituisce i campi cambiati.
func updateCampaignFields(ctx context.Context, q *knowledgesql.Queries, c *campaignRow, in ReadingInput, k *kbRow) ([]string, error) {
	changed := []string{}
	if n := strings.TrimSpace(in.Name); n != "" && n != c.name {
		if utf8.RuneCountInString(n) > 200 {
			return nil, engine.TooLong("name", 200, "nome troppo lungo (massimo 200 caratteri)")
		}
		if err := q.RenameCampaign(ctx, knowledgesql.RenameCampaignParams{ID: c.id, Name: n}); err != nil {
			return nil, err
		}
		c.name = n
		changed = append(changed, "name")
	}
	if due, set, err := parseDue(in.DueDate); err != nil {
		return nil, err
	} else if set {
		if err := q.SetCampaignDue(ctx, knowledgesql.SetCampaignDueParams{ID: c.id, DueDate: due}); err != nil {
			return nil, err
		}
		c.due = due
		changed = append(changed, "due_date")
	}
	if in.Version != 0 && in.Version != c.version {
		if in.Version < 1 || in.Version > k.version {
			return nil, engine.NotFound("version", "", "la versione %d non esiste", in.Version)
		}
		if err := q.SetCampaignVersion(ctx, knowledgesql.SetCampaignVersionParams{ID: c.id, Version: int32(in.Version)}); err != nil {
			return nil, err
		}
		c.version = in.Version
		changed = append(changed, "version")
	}
	if in.ReopenOnApproval != nil {
		if err := q.SetCampaignReopen(ctx, knowledgesql.SetCampaignReopenParams{ID: c.id, Reopen: *in.ReopenOnApproval}); err != nil {
			return nil, err
		}
		changed = append(changed, "reopen_on_approval")
	}
	if in.RenewDays != nil {
		if err := q.SetCampaignRenewDays(ctx, knowledgesql.SetCampaignRenewDaysParams{ID: c.id, RenewDays: int32(*in.RenewDays)}); err != nil {
			return nil, err
		}
	}
	if in.RemindDays != nil {
		if err := q.SetCampaignRemindDays(ctx, knowledgesql.SetCampaignRemindDaysParams{ID: c.id, RemindDays: int32(*in.RemindDays)}); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

// changeAudience sostituisce il pubblico della campagna e restituisce le persone aggiunte.
func changeAudience(ctx context.Context, tx pgx.Tx, campaignID, spaceID string, aud []AudienceRef) ([]string, error) {
	if len(aud) == 0 {
		return nil, engine.Required("audience", "indica chi deve leggere: persone, gruppi o ruoli")
	}
	res, err := resolveAudience(ctx, tx, spaceID, aud)
	if err != nil {
		return nil, err
	}
	if len(res.People) == 0 {
		return nil, engine.InvalidCode("validation.knowledge.audience_cannot_read", "audience", "il pubblico scelto non contiene persone che possano leggere lo spazio")
	}
	if err := replaceAudience(ctx, tx, campaignID, aud); err != nil {
		return nil, err
	}
	return syncTargets(ctx, tx, campaignID, spaceID)
}

// changeCampaignStatus chiude o riapre la campagna e restituisce che cosa è cambiato (vuoto se nulla).
func changeCampaignStatus(ctx context.Context, q *knowledgesql.Queries, c *campaignRow, status string) (string, error) {
	switch status {
	case "":
	case campaignClosed:
		if c.status != campaignClosed {
			return "closed", q.CloseCampaign(ctx, c.id)
		}
	case campaignActive:
		if c.status != campaignActive {
			return "reopened", q.ReactivateCampaign(ctx, c.id)
		}
	default:
		return "", engine.InvalidValue("status", "stato non valido")
	}
	return "", nil
}

// ConfirmReading registra «Ho letto e compreso» sulla versione richiesta dalla campagna.
func (s *Service) ConfirmReading(ctx context.Context, tx pgx.Tx, actor engine.Actor, campaignID string, version int) (*Readings, error) {
	c, err := loadCampaign(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	el, sp, k, err := s.loadPage(ctx, tx, actor, c.pageID, false)
	if err != nil {
		return nil, err
	}
	if actor.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	q := knowledgesql.New(tx)
	target, err := q.IsCampaignTarget(ctx, knowledgesql.IsCampaignTargetParams{CampaignID: c.id, MemberID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	if !target {
		return nil, engine.ErrForbidden
	}
	if c.status != campaignActive {
		return nil, engine.InvalidCode("validation.knowledge.campaign_closed", "campaign", "la campagna è chiusa")
	}
	if version != c.version {
		return nil, engine.InvalidParams("validation.knowledge.reading_version_stale", "version", map[string]any{"version": c.version}, "la versione da leggere è la %d: ricarica la pagina", c.version)
	}
	created, err := q.ConfirmReading(ctx, knowledgesql.ConfirmReadingParams{CampaignID: c.id, MemberID: actor.MemberID, Version: int32(c.version)})
	if err != nil {
		return nil, err
	}
	if created > 0 {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.confirm", EntityType: TypePage, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			CampaignID string `json:"campaign_id"`
			Version    int    `json:"version"`
		}{c.id, c.version}); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "page", "reading_confirmed", readingActivity{c.name, c.version}, nil); err != nil {
			return nil, err
		}
	}
	return s.readingsView(ctx, tx, actor, el, sp, k)
}

// pendingOf: persone del pubblico che non hanno ancora confermato la versione da leggere.
func pendingOf(ctx context.Context, tx pgx.Tx, campaignID string, version int) ([]string, error) {
	return knowledgesql.New(tx).PendingReaders(ctx, knowledgesql.PendingReadersParams{CampaignID: campaignID, Version: int32(version)})
}

// RemindReading sollecita subito chi non ha ancora confermato (al più ogni 12 ore).
func (s *Service) RemindReading(ctx context.Context, tx pgx.Tx, actor engine.Actor, campaignID string) (*Readings, error) {
	c, err := loadCampaign(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	el, sp, k, err := s.loadPage(ctx, tx, actor, c.pageID, false)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canManageReadings(ctx, tx, actor, el, sp); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	if c.status != campaignActive {
		return nil, engine.InvalidCode("validation.knowledge.campaign_closed", "campaign", "la campagna è chiusa")
	}
	q := knowledgesql.New(tx)
	last, err := q.LastManualReminder(ctx, c.id)
	if err != nil {
		return nil, err
	}
	if last != nil && time.Since(*last) < manualRemindGap {
		return nil, engine.InvalidParams("validation.knowledge.reminder_too_soon", "campaign", map[string]any{"time": last.Local().Format("15:04")}, "hai già sollecitato alle %s: riprova più tardi", last.Local().Format("15:04"))
	}
	pending, err := pendingOf(ctx, tx, c.id, c.version)
	if err != nil {
		return nil, err
	}
	if err := q.MarkManualReminder(ctx, c.id); err != nil {
		return nil, err
	}
	if err := emitReading(ctx, tx, el.ID, actor.MemberID, pending, "reading_reminder", c.name, c.version, dueText(c.due)); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.remind", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		CampaignID string `json:"campaign_id"`
		People     int    `json:"people"`
	}{c.id, len(pending)}); err != nil {
		return nil, err
	}
	return s.readingsView(ctx, tx, actor, el, sp, k)
}

// ReadingCSV è l'esportazione per l'audit: una riga per persona, con la conferma sulla
// versione richiesta e le conferme di versioni precedenti.
func (s *Service) ReadingCSV(ctx context.Context, tx pgx.Tx, actor engine.Actor, campaignID string) (string, []byte, error) {
	c, err := loadCampaign(ctx, tx, campaignID)
	if err != nil {
		return "", nil, err
	}
	el, sp, _, err := s.loadPage(ctx, tx, actor, c.pageID, false)
	if err != nil {
		return "", nil, err
	}
	if ok, err := s.canManageReadings(ctx, tx, actor, el, sp); err != nil {
		return "", nil, err
	} else if !ok {
		return "", nil, engine.ErrForbidden
	}
	rows, err := knowledgesql.New(tx).ReadingExportRows(ctx, knowledgesql.ReadingExportRowsParams{CampaignID: c.id, Version: int32(c.version)})
	if err != nil {
		return "", nil, err
	}
	var b bytes.Buffer
	b.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&b)
	w.Comma = ';'
	due := dueText(c.due)
	_ = w.Write([]string{"documento", "titolo", "campagna", "versione da leggere", "scadenza", "persona", "email", "stato", "confermata il (UTC)", "conferme di altre versioni"})
	late := c.due != nil && c.due.Before(time.Now().Truncate(24*time.Hour))
	for _, r := range rows {
		state, when := "da confermare", ""
		switch {
		case r.ConfirmedAt != nil:
			state, when = "confermata", r.ConfirmedAt.UTC().Format("2006-01-02 15:04")
		case late && c.status == campaignActive:
			state = "in ritardo"
		}
		_ = w.Write([]string{csvCell(el.Key), csvCell(el.Title), csvCell(c.name), strconv.Itoa(c.version), due, csvCell(r.Name), csvCell(r.Email), state, when, csvCell(r.Others)})
	}
	w.Flush()
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.export", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		CampaignID string `json:"campaign_id"`
	}{c.id}); err != nil {
		return "", nil, err
	}
	return "letture-" + el.Key + "-v" + strconv.Itoa(c.version) + "-" + time.Now().Format(time.DateOnly) + ".csv", b.Bytes(), nil
}

// csvCell neutralizza le formule: un testo che inizia con = + - @ si aprirebbe come calcolo.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// reopenCampaigns: una nuova versione approvata riapre le campagne che lo prevedono, sulla
// versione nuova e con una scadenza nuova; chi doveva leggere ne è avvisato.
func (s *Service) reopenCampaigns(ctx context.Context, tx pgx.Tx, pageID, spaceID, actorID string, version int) error {
	list, err := knowledgesql.New(tx).ReopenCampaigns(ctx, knowledgesql.ReopenCampaignsParams{PageID: pageID, Version: int32(version)})
	if err != nil {
		return err
	}
	for _, r := range list {
		if _, err := syncTargets(ctx, tx, r.ID, spaceID); err != nil {
			return err
		}
		people, err := pendingOf(ctx, tx, r.ID, version)
		if err != nil {
			return err
		}
		if err := emitReading(ctx, tx, pageID, actorID, people, "reading_reopened", r.Name, version, dueText(r.DueDate)); err != nil {
			return err
		}
	}
	return nil
}

// facts: «missing_readings» è il numero di persone che devono ancora confermare in tutte le
// campagne attive della pagina; si può usare nelle condizioni del processo (per esempio per
// non rendere obsoleto un documento finché qualcuno non l'ha letto).
func (s *Service) facts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	// «titolo»: il nome del documento, per le condizioni di «Chi approva».
	f.Set("title", el.Title)
	n, err := knowledgesql.New(tx).MissingReadings(ctx, el.ID)
	if err != nil {
		return err
	}
	f.Set("missing_readings", float64(n))
	return nil
}

// checkReadingReminders manda i promemoria delle campagne del tenant: prima della scadenza
// (una volta per scadenza) e, a campagna scaduta, ogni settimana, a chi non ha confermato; a
// chi l'ha aperta arriva il riepilogo dei ritardi.
func (s *Service) checkReadingReminders(ctx context.Context, tx pgx.Tx) (int, error) {
	q := knowledgesql.New(tx)
	list, err := q.DueCampaigns(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for _, d := range list {
		if _, err := syncTargets(ctx, tx, d.ID, d.SpaceID); err != nil {
			return sent, err
		}
		pending, err := pendingOf(ctx, tx, d.ID, int(d.Version))
		if err != nil {
			return sent, err
		}
		if len(pending) == 0 {
			continue
		}
		switch {
		case !d.Late && (d.RemindedFor == nil || !d.RemindedFor.Equal(d.DueDate)):
			if err := emitReading(ctx, tx, d.PageID, "", pending, "reading_reminder", d.Name, int(d.Version), d.DueDate.Format(time.DateOnly)); err != nil {
				return sent, err
			}
			if err := q.MarkReminderSent(ctx, d.ID); err != nil {
				return sent, err
			}
			sent++
		case d.Late && (d.OverdueRemindedOn == nil || today.Sub(*d.OverdueRemindedOn) >= overdueEvery*24*time.Hour):
			if err := remindOverdue(ctx, tx, d, pending); err != nil {
				return sent, err
			}
			if err := q.MarkOverdueReminded(ctx, d.ID); err != nil {
				return sent, err
			}
			sent++
		}
	}
	return sent, nil
}

// remindOverdue sollecita chi non ha confermato una campagna scaduta e manda il riepilogo a chi l'ha aperta.
func remindOverdue(ctx context.Context, tx pgx.Tx, d knowledgesql.DueCampaignsRow, pending []string) error {
	due := d.DueDate.Format(time.DateOnly)
	if err := emitReading(ctx, tx, d.PageID, "", pending, "reading_overdue", d.Name, int(d.Version), due); err != nil {
		return err
	}
	if d.Creator == "" {
		return nil
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindDocument, ElementID: d.PageID, Members: []string{d.Creator}}, struct {
		Event   string `json:"event"`
		Version int32  `json:"version"`
		Name    string `json:"name"`
		Due     string `json:"due"`
		Missing int    `json:"missing"`
	}{"reading_overdue_summary", d.Version, d.Name, due, len(pending)})
	return err
}
