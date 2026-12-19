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
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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

const campaignSelect = `
	select c.id, c.number, c.kind, c.title, c.description, c.status, c.scope, c.default_reviewer_id, dr.display_name,
	       c.reviewers, to_char(c.due_on, 'YYYY-MM-DD'), c.reminder_days, c.undecided, c.evidence_valid_days, c.evidence, c.evidence_note,
	       c.created_by, cb.display_name, c.created_at, c.launched_by, lb.display_name, c.launched_at, c.closed_by, xb.display_name, c.closed_at,
	       c.status = 'open' and c.due_on is not null and c.due_on < current_date,
	       (select jsonb_build_object(
	          'total', count(*),
	          'pending', count(*) filter (where i.decision = 'pending'),
	          'keep', count(*) filter (where i.decision = 'keep'),
	          'revoke', count(*) filter (where i.decision = 'revoke'),
	          'auto_keep', count(*) filter (where i.decision = 'keep' and i.auto_decided),
	          'auto_revoke', count(*) filter (where i.decision = 'revoke' and i.auto_decided),
	          'applied', count(*) filter (where i.outcome in ('applied', 'idp_done', 'app_verified', 'manual_done', 'gone')),
	          'to_apply', count(*) filter (where i.outcome = 'to_apply'),
	          'idp_todo', count(*) filter (where i.outcome = 'idp_todo'),
	          'app_requested', count(*) filter (where i.outcome = 'app_requested'),
	          'failed', count(*) filter (where i.outcome = 'failed'),
	          'reviewers', count(distinct i.reviewer_id),
	          'unassigned', count(*) filter (where i.reviewer_id is null and i.decision = 'pending'))
	        from access_review_items i where i.campaign_id = c.id),
	       (select count(*) from access_review_items i where i.campaign_id = c.id and i.reviewer_id = $1::uuid and i.decision = 'pending'),
	       coalesce((select jsonb_object_agg(r.key, m.display_name) from jsonb_each_text(c.reviewers) r
	                 join members m on m.id = r.value::uuid), '{}')
	from access_campaigns c
	left join members dr on dr.tenant_id = c.tenant_id and dr.id = c.default_reviewer_id
	left join members cb on cb.tenant_id = c.tenant_id and cb.id = c.created_by
	left join members lb on lb.tenant_id = c.tenant_id and lb.id = c.launched_by
	left join members xb on xb.tenant_id = c.tenant_id and xb.id = c.closed_by`

func scanCampaign(row pgx.Row) (*Campaign, error) {
	var c Campaign
	var drID, drName, cbID, cbName, lbID, lbName, xbID, xbName *string
	var counts []byte
	if err := row.Scan(&c.ID, &c.Number, &c.Kind, &c.Title, &c.Description, &c.Status, &c.Scope, &drID, &drName,
		&c.Reviewers, &c.DueOn, &c.ReminderDays, &c.Undecided, &c.EvidenceValidDays, &c.Evidence, &c.EvidenceNote,
		&cbID, &cbName, &c.CreatedAt, &lbID, &lbName, &c.LaunchedAt, &xbID, &xbName, &c.ClosedAt, &c.Overdue,
		&counts, &c.Mine, &c.ReviewerNames); err != nil {
		return nil, err
	}
	c.DefaultReviewer, c.CreatedBy, c.LaunchedBy, c.ClosedBy = person(drID, drName), person(cbID, cbName), person(lbID, lbName), person(xbID, xbName)
	if err := jsonUnmarshal(counts, &c.Counts); err != nil {
		return nil, err
	}
	normScope(&c.Scope)
	if c.Reviewers == nil {
		c.Reviewers = map[string]string{}
	}
	if c.Evidence == nil {
		c.Evidence = []EvidenceRef{}
	}
	return &c, nil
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
	where := ` where c.status <> 'draft' and exists (select 1 from access_review_items i where i.campaign_id = c.id and i.reviewer_id = $1::uuid)`
	if CanSeeCampaigns(a) {
		where = ` where true`
		if !canManage(a) {
			where += ` and c.status <> 'draft'`
		}
	}
	rows, err := tx.Query(ctx, campaignSelect+where+` order by (c.status = 'closed'), c.number desc limit 500`, sqlval.Nullable(a.MemberID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Campaign{}
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, err
		}
		c.CanManage = canManage(a)
		out = append(out, *c)
	}
	return out, rows.Err()
}

// load legge una campagna per numero o identificativo, con il controllo di lettura.
func (s *Service) load(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, lock bool) (*Campaign, error) {
	ref = strings.TrimSpace(ref)
	var where string
	var arg any
	if n, err := strconv.Atoi(ref); err == nil && n > 0 {
		where, arg = ` where c.number = $2`, n
	} else if validID(ref) {
		where, arg = ` where c.id = $2::uuid`, ref
	} else {
		return nil, engine.ErrNotFound
	}
	q := campaignSelect + where
	if lock {
		q += ` for update of c`
	}
	c, err := scanCampaign(tx.QueryRow(ctx, q, sqlval.Nullable(a.MemberID), arg))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.CanManage = canManage(a)
	if canManage(a) || (CanSeeCampaigns(a) && c.Status != "draft") {
		return c, nil
	}
	if c.Status != "draft" {
		var mine bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from access_review_items where campaign_id = $1 and reviewer_id = $2::uuid)`,
			c.ID, sqlval.Nullable(a.MemberID)).Scan(&mine); err != nil {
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
	if !draft && (in.Scope != nil || in.Reviewers != nil || in.DefaultReviewerID != nil) {
		return invalid("validation.access.launched", "scope", "perimetro e revisori si scelgono prima del lancio: dopo si riassegnano le voci")
	}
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
	if in.Scope != nil {
		sc := *in.Scope
		normScope(&sc)
		if c.Kind == KindRegia {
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
		} else {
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
		}
		if len(sc.Controls) > 50 {
			return invalid("validation.access.controls", "scope", "al massimo 50 controlli")
		}
		c.Scope = sc
	}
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
	var ok bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from members where id = $1 and status = 'active' and account_id is not null)`, id).Scan(&ok); err != nil {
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
	if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtext('access_campaigns:' || app_tenant()::text))"); err != nil {
		return nil, err
	}
	id := db.NewID()
	if _, err := tx.Exec(ctx, `insert into access_campaigns (tenant_id, id, number, kind, title, description, scope, default_reviewer_id, reviewers,
		due_on, reminder_days, undecided, evidence_valid_days, created_by)
		values (app_tenant(), $1, (select coalesce(max(number), 0) + 1 from access_campaigns), $2, $3, $4, $5, $6, $7, $8::date, $9, $10, $11, $12)`,
		id, c.Kind, c.Title, c.Description, c.Scope, personID(c.DefaultReviewer), c.Reviewers, c.DueOn, c.ReminderDays, c.Undecided,
		c.EvidenceValidDays, sqlval.Nullable(a.MemberID)); err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, a, "access.campaign.create", id, map[string]any{"kind": c.Kind}); err != nil {
		return nil, err
	}
	return s.load(ctx, tx, a, id, false)
}

func personID(p *Person) any {
	if p == nil {
		return nil
	}
	return p.ID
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
	if _, err := tx.Exec(ctx, `update access_campaigns set title = $2, description = $3, scope = $4, default_reviewer_id = $5, reviewers = $6,
		due_on = $7::date, reminder_days = $8, undecided = $9, evidence_valid_days = $10,
		overdue_noticed_on = case when $7::date is distinct from due_on then null else overdue_noticed_on end where id = $1`,
		c.ID, c.Title, c.Description, c.Scope, personID(c.DefaultReviewer), c.Reviewers, c.DueOn, c.ReminderDays, c.Undecided, c.EvidenceValidDays); err != nil {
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
	if _, err := tx.Exec(ctx, "delete from access_campaigns where id = $1", c.ID); err != nil {
		return err
	}
	return audited(ctx, tx, a, "access.campaign.delete", c.ID, map[string]any{"number": c.Number})
}

func audited(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string, payload map[string]any) error {
	return auditAppend(ctx, tx, a, action, "access_campaign", id, payload)
}
