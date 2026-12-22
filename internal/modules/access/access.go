// Package access è la revisione periodica degli accessi (docs/development/access-review.md):
// campagne in cui chi è responsabile conferma o revoca ruoli, gruppi ed esterni di Regia, oppure i
// conti delle applicazioni del catalogo importati da CSV o dall'API; scadenze degli accessi;
// promemoria; evidenza automatica per la conformità (collettore iam.access_review) e storico per
// l'auditor.
//
// Regole:
//   - una revoca segue le regole di sempre (admin/review.go): nessuno toglie quello che non
//     potrebbe dare. Se il revisore non ha i permessi la revoca resta «da applicare» per chi
//     gestisce le campagne, che la applica con le stesse regole;
//   - l'appartenenza a un gruppo governato dall'IdP la decide l'IdP: la revoca diventa una
//     segnalazione «da fare nell'IdP», che si chiude da sola quando l'IdP toglie la persona;
//   - la revoca dell'accesso di un esterno è la sospensione unica (fonte admin);
//   - la revoca su un'applicazione è una richiesta: si verifica da sola al primo import in cui il
//     conto o il ruolo non c'è più, oppure si segna eseguita con una nota;
//   - nessuno rivede i propri accessi;
//   - la campagna chiusa non cambia più (le revoche già richieste seguono il loro corso).
package access

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/access/internal/accesssql"
	"regia/internal/modules/grc"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

const (
	// Collector è il collettore delle evidenze automatiche: alimenta anche il fatto
	// access_review_days dei controlli vivi (grc/living.go).
	Collector = "iam.access_review"

	KindRegia = "regia"
	KindApps  = "applications"

	// Parti di una campagna su Regia.
	PartRoles      = "roles"       // ruoli dati direttamente alle persone
	PartGroups     = "groups"      // appartenenze ai gruppi
	PartGroupRoles = "group_roles" // ruoli dati ai gruppi
	PartExternals  = "externals"   // persone senza ruoli propri (esterni)

	// dormantDays: senza accessi da tanto, la voce lo segnala al revisore.
	dormantDays = 90
	maxItems    = 20000
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func validID(s string) bool { return uuidRe.MatchString(s) }

// Service è la revisione degli accessi.
type Service struct {
	db      *db.DB
	grc     *grc.Service
	baseURL string
	Now     func() time.Time
}

// New crea il servizio. grc può essere nil: le campagne si chiudono lo stesso, senza evidenza.
func New(d *db.DB, g *grc.Service, baseURL string) *Service {
	return &Service{db: d, grc: g, baseURL: strings.TrimRight(baseURL, "/"), Now: time.Now}
}

func canManage(a engine.Actor) bool { return a.Has(rbac.AccessReview) }

// canAudit: chi gestisce le campagne e l'auditor (in sola lettura).
func canAudit(a engine.Actor) bool { return a.Has(rbac.AccessReview) || a.Has(rbac.AuditRead) }

// CanSeeCampaigns: chi vede tutte le campagne (non in bozza) e le loro voci, in sola lettura: chi le
// gestisce, l'auditor e la conformità (grc.read, grc.admin), perché l'esito diventa un'evidenza dei
// suoi controlli. I conti delle applicazioni restano a chi gestisce e all'auditor (canAudit).
func CanSeeCampaigns(a engine.Actor) bool {
	return canAudit(a) || a.Has(rbac.GRCRead) || a.Has(rbac.GRCAdmin)
}

func invalid(code, field, msg string) error { return engine.InvalidCode(code, field, "%s", msg) }

// Person è una persona con il nome.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Scope è il perimetro di una campagna.
type Scope struct {
	// Regia: parti (roles, groups, group_roles, externals) e filtri (vuoti = tutti).
	Parts  []string `json:"parts"`
	Roles  []string `json:"roles"`
	Groups []string `json:"groups"`
	// Applicazioni: gli identificativi delle applicazioni del catalogo.
	Applications []string `json:"applications"`
	// Controlli della conformità a cui legare l'evidenza (oltre a quelli iscritti al collettore).
	Controls []string `json:"controls"`
}

// CampaignInput crea o modifica una campagna.
type CampaignInput struct {
	Kind              string            `json:"kind"`
	Title             *string           `json:"title"`
	Description       *string           `json:"description"`
	DueOn             *string           `json:"due_on"`
	ReminderDays      *int              `json:"reminder_days"`
	Undecided         *string           `json:"undecided"`
	EvidenceValidDays *int              `json:"evidence_valid_days"`
	DefaultReviewerID *string           `json:"default_reviewer_id"`
	Reviewers         map[string]string `json:"reviewers"`
	Scope             *Scope            `json:"scope"`
}

// EvidenceRef è un'evidenza registrata alla chiusura.
type EvidenceRef struct {
	Key         string `json:"key"`
	Application string `json:"application,omitempty"`
}

// Counts riassume le voci di una campagna.
type Counts struct {
	Total   int `json:"total"`
	Pending int `json:"pending"`
	Keep    int `json:"keep"`
	Revoke  int `json:"revoke"`
	// Non decise da nessuno: alla chiusura la regola della campagna le ha mantenute o revocate. Sono
	// comprese in Keep e Revoke.
	AutoKeep     int `json:"auto_keep"`
	AutoRevoke   int `json:"auto_revoke"`
	Applied      int `json:"applied"`
	ToApply      int `json:"to_apply"`
	IdPTodo      int `json:"idp_todo"`
	AppRequested int `json:"app_requested"`
	Failed       int `json:"failed"`
	Reviewers    int `json:"reviewers"`
	Unassigned   int `json:"unassigned"`
}

// Campaign è una campagna con il riepilogo.
type Campaign struct {
	ID                string            `json:"id"`
	Number            int               `json:"number"`
	Kind              string            `json:"kind"`
	Title             string            `json:"title"`
	Description       string            `json:"description"`
	Status            string            `json:"status"`
	Scope             Scope             `json:"scope"`
	DefaultReviewer   *Person           `json:"default_reviewer"`
	Reviewers         map[string]string `json:"reviewers"`
	ReviewerNames     map[string]string `json:"reviewer_names"`
	DueOn             *string           `json:"due_on"`
	ReminderDays      int               `json:"reminder_days"`
	Undecided         string            `json:"undecided"`
	EvidenceValidDays int               `json:"evidence_valid_days"`
	Evidence          []EvidenceRef     `json:"evidence"`
	EvidenceNote      string            `json:"evidence_note"`
	CreatedBy         *Person           `json:"created_by"`
	CreatedAt         time.Time         `json:"created_at"`
	LaunchedBy        *Person           `json:"launched_by"`
	LaunchedAt        *time.Time        `json:"launched_at"`
	ClosedBy          *Person           `json:"closed_by"`
	ClosedAt          *time.Time        `json:"closed_at"`
	Overdue           bool              `json:"overdue"`
	Counts            Counts            `json:"counts"`
	// Mine: le voci assegnate a chi legge, ancora da decidere.
	Mine      int  `json:"mine"`
	CanManage bool `json:"can_manage"`
}

func person(id, name *string) *Person {
	if id == nil {
		return nil
	}
	n := ""
	if name != nil {
		n = *name
	}
	return &Person{ID: *id, Name: n}
}

// campaignOf costruisce la campagna da una riga di lettura (elenco, per riferimento o con blocco: stesse colonne).
func campaignOf(r accesssql.ListCampaignsRow) (*Campaign, error) {
	c := &Campaign{ID: r.ID, Number: int(r.Number), Kind: r.Kind, Title: r.Title, Description: r.Description, Status: r.Status,
		DefaultReviewer: person(r.DefaultReviewerID, r.DefaultReviewerName), DueOn: r.DueOn, ReminderDays: int(r.ReminderDays),
		Undecided: r.Undecided, EvidenceValidDays: int(r.EvidenceValidDays), EvidenceNote: r.EvidenceNote,
		CreatedBy: person(r.CreatedBy, r.CreatedByName), CreatedAt: r.CreatedAt, LaunchedBy: person(r.LaunchedBy, r.LaunchedByName),
		LaunchedAt: r.LaunchedAt, ClosedBy: person(r.ClosedBy, r.ClosedByName), ClosedAt: r.ClosedAt,
		Overdue: r.Overdue != nil && *r.Overdue, Mine: int(r.Mine)}
	for _, f := range []struct {
		raw []byte
		to  any
	}{{r.Scope, &c.Scope}, {r.Reviewers, &c.Reviewers}, {r.Evidence, &c.Evidence}, {r.ReviewerNames, &c.ReviewerNames}, {r.Counts, &c.Counts}} {
		if err := jsonUnmarshal(f.raw, f.to); err != nil {
			return nil, err
		}
	}
	normScope(&c.Scope)
	if c.Reviewers == nil {
		c.Reviewers = map[string]string{}
	}
	if c.Evidence == nil {
		c.Evidence = []EvidenceRef{}
	}
	return c, nil
}

func normScope(s *Scope) {
	for _, p := range []*[]string{&s.Parts, &s.Roles, &s.Groups, &s.Applications, &s.Controls} {
		if *p == nil {
			*p = []string{}
		}
	}
}

// List elenca le campagne: tutte a chi le gestisce o le audita, a un revisore quelle in cui ha voci.
func (s *Service) List(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]Campaign, error) {
	rows, err := accesssql.New(tx).ListCampaigns(ctx, accesssql.ListCampaignsParams{Viewer: sqlval.OptionalString(a.MemberID),
		OnlyMine: !CanSeeCampaigns(a), WithDrafts: canManage(a)})
	if err != nil {
		return nil, err
	}
	out := []Campaign{}
	for _, r := range rows {
		c, err := campaignOf(r)
		if err != nil {
			return nil, err
		}
		c.CanManage = canManage(a)
		out = append(out, *c)
	}
	return out, nil
}

// readCampaign legge una campagna per numero o identificativo; con lock blocca la riga fino alla fine della transazione.
func readCampaign(ctx context.Context, tx pgx.Tx, viewer, ref string, lock bool) (*Campaign, error) {
	p := accesssql.CampaignByRefParams{Viewer: sqlval.OptionalString(viewer)}
	if n, err := strconv.Atoi(ref); err == nil && n > 0 {
		// Il numero arriva dall'URL: fuori dall'intervallo di un intero a 32 bit la lettura fallisce, non cerca un altro numero.
		v, err := sqlval.Int32(n)
		if err != nil {
			return nil, err
		}
		p.Number = &v
	} else if validID(ref) {
		p.ID = &ref
	} else {
		return nil, engine.ErrNotFound
	}
	q := accesssql.New(tx)
	var row accesssql.ListCampaignsRow
	var err error
	if lock {
		var r accesssql.CampaignByRefForUpdateRow
		r, err = q.CampaignByRefForUpdate(ctx, accesssql.CampaignByRefForUpdateParams(p))
		row = accesssql.ListCampaignsRow(r)
	} else {
		var r accesssql.CampaignByRefRow
		r, err = q.CampaignByRef(ctx, p)
		row = accesssql.ListCampaignsRow(r)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return campaignOf(row)
}

// load legge una campagna per numero o identificativo, con il controllo di lettura.
func (s *Service) load(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, lock bool) (*Campaign, error) {
	c, err := readCampaign(ctx, tx, a.MemberID, strings.TrimSpace(ref), lock)
	if err != nil {
		return nil, err
	}
	c.CanManage = canManage(a)
	if canManage(a) || (CanSeeCampaigns(a) && c.Status != "draft") {
		return c, nil
	}
	if c.Status != "draft" {
		mine, err := accesssql.New(tx).ReviewerHasItems(ctx, accesssql.ReviewerHasItemsParams{CampaignID: c.ID, Viewer: sqlval.OptionalString(a.MemberID)})
		if err != nil {
			return nil, err
		}
		if mine {
			return c, nil
		}
	}
	return nil, engine.ErrNotFound
}

// Get restituisce una campagna.
func (s *Service) Get(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*Campaign, error) {
	return s.load(ctx, tx, a, ref, false)
}

func checkDay(field string, v string) (*string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil, nil
	}
	if _, err := time.Parse(time.DateOnly, v); err != nil {
		return nil, invalid("validation.access.bad_date", field, "data non valida (AAAA-MM-GG)")
	}
	return &v, nil
}

// apply copia in c i campi dell'input, con i controlli.
func (s *Service) applyInput(ctx context.Context, tx pgx.Tx, c *Campaign, in CampaignInput, draft bool) error {
	if err := s.applyTexts(c, in); err != nil {
		return err
	}
	if err := applyLimits(c, in); err != nil {
		return err
	}
	if !draft && (in.Scope != nil || in.Reviewers != nil || in.DefaultReviewerID != nil) {
		return invalid("validation.access.launched", "scope", "perimetro e revisori si scelgono prima del lancio: dopo si riassegnano le voci")
	}
	if err := applyReviewers(ctx, tx, c, in); err != nil {
		return err
	}
	if in.Scope != nil {
		return applyScope(ctx, tx, c, *in.Scope)
	}
	return nil
}

// applyTexts copia titolo, descrizione e scadenza.
func (s *Service) applyTexts(c *Campaign, in CampaignInput) error {
	if in.Title != nil {
		t := strings.Join(strings.Fields(*in.Title), " ")
		if t == "" || len([]rune(t)) > 200 {
			return invalid("validation.access.title", "title", "serve un titolo (massimo 200 caratteri)")
		}
		c.Title = t
	}
	if in.Description != nil {
		if len(*in.Description) > 4000 {
			return engine.TooLong("description", 4000, "descrizione troppo lunga")
		}
		c.Description = strings.TrimSpace(*in.Description)
	}
	if in.DueOn != nil {
		d, err := checkDay("due_on", *in.DueOn)
		if err != nil {
			return err
		}
		if d != nil && *d < s.Now().Format(time.DateOnly) {
			return invalid("validation.access.due_past", "due_on", "la scadenza deve essere oggi o nel futuro")
		}
		c.DueOn = d
	}
	return nil
}

// applyLimits copia promemoria, esito delle voci non decise e validità dell'evidenza, entro i loro limiti.
func applyLimits(c *Campaign, in CampaignInput) error {
	if in.ReminderDays != nil {
		if *in.ReminderDays < 1 || *in.ReminderDays > 60 {
			return invalid("validation.access.reminder_days", "reminder_days", "promemoria ogni 1-60 giorni")
		}
		c.ReminderDays = *in.ReminderDays
	}
	if in.Undecided != nil {
		if *in.Undecided != "keep" && *in.Undecided != "revoke" {
			return invalid("validation.access.undecided", "undecided", "alla chiusura le voci non decise si mantengono (keep) o si revocano (revoke)")
		}
		c.Undecided = *in.Undecided
	}
	if in.EvidenceValidDays != nil {
		if *in.EvidenceValidDays < 1 || *in.EvidenceValidDays > 1095 {
			return invalid("validation.access.evidence_days", "evidence_valid_days", "validità dell'evidenza fra 1 e 1095 giorni")
		}
		c.EvidenceValidDays = *in.EvidenceValidDays
	}
	return nil
}

// applyReviewers copia il revisore predefinito e quelli per gruppo, ruolo, applicazione o esterni; devono essere membri attivi.
func applyReviewers(ctx context.Context, tx pgx.Tx, c *Campaign, in CampaignInput) error {
	if in.DefaultReviewerID != nil {
		id := strings.TrimSpace(*in.DefaultReviewerID)
		if id == "" {
			c.DefaultReviewer = nil
		} else {
			if err := activeMember(ctx, tx, id, "default_reviewer_id"); err != nil {
				return err
			}
			c.DefaultReviewer = &Person{ID: id}
		}
	}
	if in.Reviewers != nil {
		out := map[string]string{}
		for k, v := range in.Reviewers {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			kind, id, _ := strings.Cut(k, ":")
			switch {
			case k == PartExternals:
			case (kind == "group" || kind == "role" || kind == "app") && validID(id):
			default:
				return invalid("validation.access.reviewer_key", "reviewers", "revisore per gruppo, ruolo, applicazione o esterni")
			}
			if err := activeMember(ctx, tx, v, "reviewers"); err != nil {
				return err
			}
			out[k] = v
		}
		c.Reviewers = out
	}
	return nil
}

// applyScope copia il perimetro: per le campagne di Regia parti, ruoli e gruppi; per le altre le applicazioni, risolte.
func applyScope(ctx context.Context, tx pgx.Tx, c *Campaign, sc Scope) error {
	normScope(&sc)
	if c.Kind == KindRegia {
		if err := regiaScope(&sc); err != nil {
			return err
		}
	} else if err := appScope(ctx, tx, &sc); err != nil {
		return err
	}
	if len(sc.Controls) > 50 {
		return invalid("validation.access.controls", "scope", "al massimo 50 controlli")
	}
	c.Scope = sc
	return nil
}

// regiaScope controlla il perimetro di una campagna sui dati di Regia.
func regiaScope(sc *Scope) error {
	sc.Applications = []string{}
	for _, p := range sc.Parts {
		if p != PartRoles && p != PartGroups && p != PartGroupRoles && p != PartExternals && p != PartUnitAssignments {
			return invalid("validation.access.part", "scope", "parte non valida")
		}
	}
	for _, list := range [][]string{sc.Roles, sc.Groups} {
		for _, id := range list {
			if !validID(id) {
				return invalid("validation.access.scope_id", "scope", "ruolo o gruppo inesistente")
			}
		}
	}
	return nil
}

// appScope risolve le applicazioni del perimetro di una campagna su applicazioni.
func appScope(ctx context.Context, tx pgx.Tx, sc *Scope) error {
	sc.Parts, sc.Roles, sc.Groups = []string{}, []string{}, []string{}
	apps := []string{}
	for _, ref := range sc.Applications {
		app, err := resolveApp(ctx, tx, ref)
		if err != nil {
			return err
		}
		apps = append(apps, app.ID)
	}
	sc.Applications = dedupe(apps)
	return nil
}

func dedupe(v []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range v {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func activeMember(ctx context.Context, tx pgx.Tx, id, field string) error {
	if !validID(id) {
		return invalid("validation.access.reviewer", field, "revisore inesistente o non attivo")
	}
	ok, err := accesssql.New(tx).ActiveReviewerExists(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("validation.access.reviewer", field, "revisore inesistente o non attivo")
	}
	return nil
}

// Create crea una campagna in bozza.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, a engine.Actor, in CampaignInput) (*Campaign, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	if in.Kind != KindRegia && in.Kind != KindApps {
		return nil, invalid("validation.access.kind", "kind", "tipo di campagna: regia o applications")
	}
	c := &Campaign{Kind: in.Kind, ReminderDays: 7, Undecided: "keep", EvidenceValidDays: 365, Reviewers: map[string]string{}}
	if in.Kind == KindRegia {
		c.Scope.Parts = []string{PartRoles, PartGroups, PartGroupRoles, PartExternals}
	}
	normScope(&c.Scope)
	if in.Title == nil {
		return nil, invalid("validation.access.title", "title", "serve un titolo (massimo 200 caratteri)")
	}
	if err := s.applyInput(ctx, tx, c, in, true); err != nil {
		return nil, err
	}
	q := accesssql.New(tx)
	if err := q.LockCampaignNumbers(ctx); err != nil {
		return nil, err
	}
	id := db.NewID()
	scope, reviewers, err := campaignJSON(c)
	if err != nil {
		return nil, err
	}
	if err := q.InsertCampaign(ctx, accesssql.InsertCampaignParams{ID: id, Kind: c.Kind, Title: c.Title, Description: c.Description,
		Scope: scope, DefaultReviewerID: defaultReviewerID(c), Reviewers: reviewers, DueOn: c.DueOn, ReminderDays: int32(c.ReminderDays),
		Undecided: c.Undecided, EvidenceValidDays: int32(c.EvidenceValidDays), CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, a, "access.campaign.create", id, campaignCreatedPayload{Kind: c.Kind}); err != nil {
		return nil, err
	}
	return s.load(ctx, tx, a, id, false)
}

func defaultReviewerID(c *Campaign) *string {
	if c.DefaultReviewer == nil {
		return nil
	}
	return &c.DefaultReviewer.ID
}

// campaignJSON serializza perimetro e revisori, le due colonne JSON che la campagna riscrive.
func campaignJSON(c *Campaign) (scope, reviewers []byte, err error) {
	if scope, err = json.Marshal(c.Scope); err != nil {
		return nil, nil, err
	}
	reviewers, err = json.Marshal(c.Reviewers)
	return scope, reviewers, err
}

// Update modifica una campagna: tutto in bozza; titolo, descrizione, scadenza, promemoria e
// regola di chiusura quando è aperta; niente quando è chiusa.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in CampaignInput) (*Campaign, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status == "closed" {
		return nil, invalid("access.closed", "status", "la campagna è chiusa")
	}
	if err := s.applyInput(ctx, tx, c, in, c.Status == "draft"); err != nil {
		return nil, err
	}
	scope, reviewers, err := campaignJSON(c)
	if err != nil {
		return nil, err
	}
	if err := accesssql.New(tx).UpdateCampaign(ctx, accesssql.UpdateCampaignParams{ID: c.ID, Title: c.Title, Description: c.Description,
		Scope: scope, DefaultReviewerID: defaultReviewerID(c), Reviewers: reviewers, DueOn: c.DueOn, ReminderDays: int32(c.ReminderDays),
		Undecided: c.Undecided, EvidenceValidDays: int32(c.EvidenceValidDays)}); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, a, "access.campaign.update", c.ID, nil); err != nil {
		return nil, err
	}
	return s.load(ctx, tx, a, c.ID, false)
}

// Delete cancella una campagna in bozza.
func (s *Service) Delete(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) error {
	if !canManage(a) {
		return engine.ErrForbidden
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return err
	}
	if c.Status != "draft" {
		return invalid("access.not_draft", "status", "si cancellano solo le bozze: una campagna lanciata resta nello storico")
	}
	if err := accesssql.New(tx).DeleteCampaign(ctx, c.ID); err != nil {
		return err
	}
	return audited(ctx, tx, a, "access.campaign.delete", c.ID, campaignDeletedPayload{Number: c.Number})
}

func audited(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload any) error {
	return auditAppend(ctx, tx, a, action, "access_campaign", id, payload)
}
