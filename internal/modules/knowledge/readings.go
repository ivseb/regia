package knowledge

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
