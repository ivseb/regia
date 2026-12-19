package sectest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Ref è un elemento citato.
type Ref struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Code  string `json:"code,omitempty"`
	Title string `json:"title"`
}

// Person è un membro con un ruolo sul test.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Brief è un test in un elenco.
type Brief struct {
	ID            string  `json:"id"`
	Key           string  `json:"key"`
	Title         string  `json:"title"`
	State         string  `json:"state"`
	StateCategory string  `json:"state_category"`
	Kind          string  `json:"kind"`
	Stage         string  `json:"stage"`
	ExternalRef   *string `json:"external_ref"`
	Provider      string  `json:"provider"`
	Applications  []Ref   `json:"applications"`
	Project       *Ref    `json:"project"`
	WindowFrom    *string `json:"window_from"`
	WindowTo      *string `json:"window_to"`
	Outcome       *string `json:"outcome"`
	ConcludedAt   *string `json:"concluded_at"`
	OpenFindings  int     `json:"open_findings"`
	Checklist     [2]int  `json:"checklist"` // fatte, totali
	Late          int     `json:"checklist_late"`
}

// View è il dettaglio del test.
type View struct {
	Brief
	Versions    map[string]string `json:"versions"` // chiave dell'applicazione → versione provata
	Scope       string            `json:"scope"`
	CostBand    string            `json:"cost_band"`
	ReportURL   *string           `json:"report_url"`
	Owners      []Person          `json:"owners"`
	Testers     []Person          `json:"testers"`
	Items       []ChecklistItem   `json:"checklist_items"`
	Findings    []FindingBrief    `json:"findings"`
	Facts       map[string]int    `json:"counts"`
	Verified    int               `json:"verified_requirements"`
	Can         Can               `json:"can"`
	CreatedByID string            `json:"created_by,omitempty"`
}

// Can sono le azioni permesse all'attore.
type Can struct {
	Edit      bool `json:"edit"`
	Findings  bool `json:"findings"`
	Verify    bool `json:"verify"`
	Configure bool `json:"configure"`
}

// FindingBrief è un rilievo del test.
type FindingBrief struct {
	ID           string   `json:"id"`
	Reference    string   `json:"reference"`
	Title        string   `json:"title"`
	Severity     string   `json:"severity"`
	Stage        string   `json:"stage"`
	Open         bool     `json:"open"`
	Application  string   `json:"application"`
	Requirements []string `json:"requirements"`
}

// CreateInput è un test da richiedere.
type CreateInput struct {
	Kind         string            `json:"kind"`
	Title        string            `json:"title"`
	Project      string            `json:"project"`
	Applications []string          `json:"applications"` // codice, chiave o id
	Versions     map[string]string `json:"versions"`     // applicazione (codice, chiave o id) → versione
	Scope        string            `json:"scope"`
	CostBand     string            `json:"cost_band"`
	Provider     string            `json:"provider"`
	ExternalRef  string            `json:"external_ref"`
	WindowFrom   string            `json:"window_from"`
	WindowTo     string            `json:"window_to"`
	Owner        string            `json:"owner"`  // membro; predefinito chi lo richiede
	Tester       string            `json:"tester"` // membro, facoltativo
}

// UpdateInput sono i campi modificabili. Un puntatore nullo non cambia il campo; una stringa vuota lo svuota
// (date, progetto, codice del fornitore, esito, link del rapporto).
type UpdateInput struct {
	Title        *string            `json:"title"`
	Kind         *string            `json:"kind"`
	Project      *string            `json:"project"`
	Applications *[]string          `json:"applications"`
	Versions     *map[string]string `json:"versions"`
	Scope        *string            `json:"scope"`
	CostBand     *string            `json:"cost_band"`
	Provider     *string            `json:"provider"`
	ExternalRef  *string            `json:"external_ref"`
	WindowFrom   *string            `json:"window_from"`
	WindowTo     *string            `json:"window_to"`
	Outcome      *string            `json:"outcome"`
	ConcludedAt  *string            `json:"concluded_at"`
	ReportURL    *string            `json:"report_url"`
	Owner        *string            `json:"owner"`
	Tester       *string            `json:"tester"`
}

// KindName è il nome del tipo di test nella lingua.
func KindName(lang, kind string) string {
	return i18n.T(lang, "sectest.kind."+kind, nil)
}

func parseDay(field, s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil, engine.DateInvalid(field, "data non valida (AAAA-MM-GG)")
	}
	return &t, nil
}

func day(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

type appInfo struct{ id, key, code, title string }

// resolveApp trova un'applicazione del catalogo da codice, chiave o id.
func resolveApp(ctx context.Context, tx pgx.Tx, ref string) (appInfo, error) {
	ref = strings.TrimSpace(ref)
	var a appInfo
	err := tx.QueryRow(ctx, `select e.id::text, e.ref, coalesce(a.code, ''), e.title from elements e
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		  and (lower(a.code) = lower($1) or e.id = element_ref_id($1) or e.id::text = $1)
		order by (lower(a.code) = lower($1)) desc nulls last limit 1`, ref).Scan(&a.id, &a.key, &a.code, &a.title)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, engine.NotFound("applications", "application", "l'applicazione %q non è nel catalogo", ref)
	}
	return a, err
}

// resolveApps risolve le applicazioni (almeno una, senza doppioni) e le versioni.
func resolveApps(ctx context.Context, tx pgx.Tx, refs []string, versions map[string]string) ([]string, map[string]string, error) {
	var ids []string
	byRef := map[string]string{}
	for _, r := range refs {
		if strings.TrimSpace(r) == "" {
			continue
		}
		a, err := resolveApp(ctx, tx, r)
		if err != nil {
			return nil, nil, err
		}
		if !slices.Contains(ids, a.id) {
			ids = append(ids, a.id)
		}
		byRef[strings.ToLower(strings.TrimSpace(r))] = a.id
	}
	if len(ids) == 0 {
		return nil, nil, engine.InvalidCode("validation.sectest.applications_required", "applications", "scegli almeno un'applicazione da provare")
	}
	out := map[string]string{}
	for r, v := range versions {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		id := byRef[strings.ToLower(strings.TrimSpace(r))]
		if id == "" {
			a, err := resolveApp(ctx, tx, r)
			if err != nil {
				return nil, nil, err
			}
			id = a.id
		}
		if !slices.Contains(ids, id) {
			return nil, nil, engine.InvalidCode("validation.sectest.version_app", "versions", "la versione indicata riguarda un'applicazione che il test non prova")
		}
		if len(v) > 100 {
			return nil, nil, engine.TooLong("versions", 100, "versione troppo lunga")
		}
		out[id] = v
	}
	return ids, out, nil
}

func (in *CreateInput) clean() error {
	in.Kind = strings.TrimSpace(in.Kind)
	if !slices.Contains(Kinds, in.Kind) {
		return engine.InvalidCode("validation.sectest.kind", "kind", "il tipo di test è pentest, dast, code_review o audit")
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Scope = strings.TrimSpace(in.Scope)
	in.CostBand = strings.TrimSpace(in.CostBand)
	in.Provider = strings.TrimSpace(in.Provider)
	in.ExternalRef = strings.TrimSpace(in.ExternalRef)
	return checkTexts(in.Scope, in.CostBand, in.Provider, in.ExternalRef)
}

func checkTexts(scope, cost, provider, ext string) error {
	switch {
	case len(scope) > 10000:
		return engine.TooLong("scope", 10000, "perimetro troppo lungo")
	case len(cost) > 200:
		return engine.TooLong("cost_band", 200, "fascia troppo lunga")
	case len(provider) > 200:
		return engine.TooLong("provider", 200, "fornitore troppo lungo")
	case len(ext) > 60:
		return engine.TooLong("external_ref", 60, "codice del fornitore troppo lungo")
	}
	return nil
}

func checkWindow(from, to *time.Time) error {
	if from != nil && to != nil && from.After(*to) {
		return engine.InvalidCode("validation.sectest.window", "window_to", "la finestra finisce prima di cominciare")
	}
	return nil
}

func (s *Service) testElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeKey {
		return nil, engine.NotFound("ref", "", "test di sicurezza %q inesistente", ref)
	}
	return el, nil
}

func duplicateRef(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && strings.Contains(pg.ConstraintName, "external_ref") {
		return engine.InvalidCode("validation.sectest.external_ref_duplicate", "external_ref", "un altro test ha già questo codice del fornitore")
	}
	return err
}

// Create richiede un test di sicurezza: nasce in «Richiesto».
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CreateInput) (*View, error) {
	if !canManage(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	if err := s.ensureType(ctx, tx, actor); err != nil {
		return nil, err
	}
	apps, versions, err := resolveApps(ctx, tx, in.Applications, in.Versions)
	if err != nil {
		return nil, err
	}
	from, err := parseDay("window_from", in.WindowFrom)
	if err != nil {
		return nil, err
	}
	to, err := parseDay("window_to", in.WindowTo)
	if err != nil {
		return nil, err
	}
	if err := checkWindow(from, to); err != nil {
		return nil, err
	}
	var projectID string
	if strings.TrimSpace(in.Project) != "" {
		p, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(in.Project))
		if err != nil || p.TypeKey != ProjType {
			return nil, engine.NotFound("project", "", "il progetto %q non esiste", in.Project)
		}
		projectID = p.ID
	}
	title := in.Title
	if title == "" {
		var codes []string
		for _, id := range apps {
			var c string
			if err := tx.QueryRow(ctx, `select coalesce(nullif(a.code, ''), e.ref) from elements e left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id where e.id = $1`, id).Scan(&c); err != nil {
				return nil, err
			}
			codes = append(codes, c)
		}
		year := s.today().Year()
		if from != nil {
			year = from.Year()
		}
		title = i18n.T(i18n.Lang(ctx), "sectest.title", i18n.P{"kind": KindName(i18n.Lang(ctx), in.Kind), "apps": strings.Join(codes, ", "), "year": strconv.Itoa(year)})
	}
	vraw, _ := json.Marshal(versions)
	act := elevated(actor)
	el, err := s.eng.Create(ctx, tx, act, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: title, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into ext_security_test (tenant_id, element_id, kind, project_element_id, application_ids, versions, scope, cost_band, provider,
			external_ref, window_from, window_to, created_by)
		values (app_tenant(), $1, $2, $3, $4::uuid[], $5, $6, $7, $8, $9, $10, $11, $12)`,
		el.ID, in.Kind, sqlval.Nullable(projectID), apps, vraw, in.Scope, in.CostBand, in.Provider, sqlval.Nullable(in.ExternalRef), from, to, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, duplicateRef(err)
	}
	if to != nil {
		if _, err := tx.Exec(ctx, `update elements set due_at = $2 where id = $1`, el.ID, to); err != nil {
			return nil, err
		}
	}
	if _, err := s.eng.StartProcess(ctx, tx, act, el); err != nil {
		return nil, err
	}
	owner := cmpOr(in.Owner, actor.MemberID)
	if owner != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, el.ID, RoleOwner, owner, "", true); err != nil {
			return nil, err
		}
	}
	if in.Tester != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, el.ID, RoleTest, in.Tester, "", true); err != nil {
			return nil, err
		}
	}
	if projectID != "" {
		// Il PM del progetto segue il test.
		if _, err := tx.Exec(ctx, `insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id, holder_unit_id)
			select app_tenant(), $1, sh.role_id, sh.member_id, sh.group_id, sh.holder_unit_id from role_assignments sh
			join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
			where sh.element_id = $2 and r.key = $3 on conflict do nothing`, el.ID, projectID, RolePM); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "sectest.create", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"kind": in.Kind, "applications": apps, "project": projectID}}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

func cmpOr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}

// Update modifica il test. Un test annullato non cambia; uno concluso cambia solo il link del rapporto.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in UpdateInput) (*View, error) {
	if !canManage(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	var cur struct {
		kind, stage, scope, cost, provider string
		ext                                *string
		versions                           []byte
		apps                               []string
		project                            *string
		from, to, concluded                *time.Time
		outcome, report                    *string
	}
	err = tx.QueryRow(ctx, `select kind, stage, scope, cost_band, provider, external_ref, versions, application_ids::text[], project_element_id::text,
			window_from, window_to, outcome, concluded_at, report_url from ext_security_test where element_id = $1 for update`, el.ID).
		Scan(&cur.kind, &cur.stage, &cur.scope, &cur.cost, &cur.provider, &cur.ext, &cur.versions, &cur.apps, &cur.project, &cur.from, &cur.to, &cur.outcome, &cur.concluded, &cur.report)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("ref", "", "test %q senza dati", ref)
	}
	if err != nil {
		return nil, err
	}
	if cur.stage == StageCancelled {
		return nil, engine.InvalidCode("validation.sectest.locked", "stage", "il test è annullato: riaprilo per modificarlo")
	}
	if cur.stage == StageConcluded {
		locked := in
		locked.ReportURL = nil
		if locked != (UpdateInput{}) {
			return nil, engine.InvalidCode("validation.sectest.concluded_locked", "stage", "il test è concluso: si può solo aggiornare il link del rapporto")
		}
	}
	if in.Kind != nil {
		k := strings.TrimSpace(*in.Kind)
		if !slices.Contains(Kinds, k) {
			return nil, engine.InvalidCode("validation.sectest.kind", "kind", "il tipo di test è pentest, dast, code_review o audit")
		}
		if k != cur.kind && cur.stage != StageRequested {
			return nil, engine.InvalidCode("validation.sectest.kind_locked", "kind", "il tipo si cambia solo finché il test è richiesto")
		}
		cur.kind = k
	}
	str := func(dst *string, p *string) {
		if p != nil {
			*dst = strings.TrimSpace(*p)
		}
	}
	str(&cur.scope, in.Scope)
	str(&cur.cost, in.CostBand)
	str(&cur.provider, in.Provider)
	ext := ""
	if cur.ext != nil {
		ext = *cur.ext
	}
	str(&ext, in.ExternalRef)
	if err := checkTexts(cur.scope, cur.cost, cur.provider, ext); err != nil {
		return nil, err
	}
	if in.Applications != nil || in.Versions != nil {
		refs := cur.apps
		if in.Applications != nil {
			refs = *in.Applications
		}
		var old map[string]string
		_ = json.Unmarshal(cur.versions, &old)
		if in.Versions != nil {
			old = *in.Versions
		}
		ids, vers, err := resolveApps(ctx, tx, refs, old)
		if err != nil {
			return nil, err
		}
		cur.apps = ids
		cur.versions, _ = json.Marshal(vers)
	}
	if in.WindowFrom != nil {
		if cur.from, err = parseDay("window_from", *in.WindowFrom); err != nil {
			return nil, err
		}
	}
	if in.WindowTo != nil {
		if cur.to, err = parseDay("window_to", *in.WindowTo); err != nil {
			return nil, err
		}
	}
	if err := checkWindow(cur.from, cur.to); err != nil {
		return nil, err
	}
	if in.Project != nil {
		cur.project = nil
		if p := strings.TrimSpace(*in.Project); p != "" {
			pe, err := s.eng.Get(ctx, tx, actor, p)
			if err != nil || pe.TypeKey != ProjType {
				return nil, engine.NotFound("project", "", "il progetto %q non esiste", p)
			}
			cur.project = &pe.ID
		}
	}
	if in.Outcome != nil {
		o := strings.TrimSpace(*in.Outcome)
		if o != "" && !slices.Contains(outcomes, o) {
			return nil, engine.InvalidCode("validation.sectest.outcome", "outcome", "l'esito è superato, superato_con_rilievi o non_superato")
		}
		cur.outcome = nil
		if o != "" {
			cur.outcome = &o
		}
	}
	if in.ConcludedAt != nil {
		if cur.concluded, err = s.concludedAt(*in.ConcludedAt); err != nil {
			return nil, err
		}
	}
	if in.ReportURL != nil {
		u := strings.TrimSpace(*in.ReportURL)
		if u != "" {
			if err := checkURL(u); err != nil {
				return nil, err
			}
			cur.report = &u
		} else {
			cur.report = nil
		}
	}
	if in.Title != nil {
		if t := strings.TrimSpace(*in.Title); t != "" {
			if _, err := tx.Exec(ctx, `update elements set title = $2, updated_at = now() where id = $1`, el.ID, t); err != nil {
				return nil, err
			}
		}
	}
	if _, err := tx.Exec(ctx, `update ext_security_test set kind = $2, scope = $3, cost_band = $4, provider = $5, external_ref = $6, versions = $7,
			application_ids = $8::uuid[], project_element_id = $9, window_from = $10, window_to = $11, outcome = $12, concluded_at = $13, report_url = $14
		where element_id = $1`, el.ID, cur.kind, cur.scope, cur.cost, cur.provider, sqlval.Nullable(ext), cur.versions, cur.apps, cur.project, cur.from, cur.to,
		cur.outcome, cur.concluded, cur.report); err != nil {
		return nil, duplicateRef(err)
	}
	if _, err := tx.Exec(ctx, `update elements set due_at = $2 where id = $1`, el.ID, cur.to); err != nil {
		return nil, err
	}
	if in.Owner != nil {
		if err := s.setRole(ctx, tx, actor, el.ID, RoleOwner, *in.Owner); err != nil {
			return nil, err
		}
	}
	if in.Tester != nil {
		if err := s.setRole(ctx, tx, actor, el.ID, RoleTest, *in.Tester); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "security_test", "update", map[string]any{"kind": cur.kind}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "sectest.update", EntityType: TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

func (s *Service) setRole(ctx context.Context, tx pgx.Tx, actor engine.Actor, elID, role, member string) error {
	member = strings.TrimSpace(member)
	if member == "" {
		_, err := tx.Exec(ctx, `delete from role_assignments where element_id = $1 and role_id = (select id from roles where key = $2)`, elID, role)
		return err
	}
	return engine.SetStakeholder(ctx, tx, actor, elID, role, member, "", true)
}

// concludedAt legge la data di conclusione (AAAA-MM-GG, a mezzogiorno di Roma); vuota la toglie.
func (s *Service) concludedAt(v string) (*time.Time, error) {
	d, err := parseDay("concluded_at", v)
	if err != nil || d == nil {
		return nil, err
	}
	t := time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, rome()).UTC()
	return &t, nil
}

func checkURL(u string) error {
	if len(u) > 2000 || !(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
		return engine.InvalidValue("report_url", "il collegamento deve cominciare con http:// o https://")
	}
	return nil
}

// actionStage porta lo stadio del test in linea con la fase del processo. Entrando in «preparing» nasce la
// lista di controllo; in «concluded» si fissa la data di conclusione.
func (s *Service) actionStage(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != TypeKey {
		return "l'azione vale solo sui test di sicurezza", nil
	}
	var prev string
	if err := tx.QueryRow(ctx, `select stage from ext_security_test where element_id = $1 for update`, el.ID).Scan(&prev); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.ErrNoEffect
		}
		return "", err
	}
	if a.Ref == StageConcluded {
		if _, err := tx.Exec(ctx, `update ext_security_test set stage = $2, concluded_at = coalesce(concluded_at, now()) where element_id = $1`, el.ID, a.Ref); err != nil {
			return "", err
		}
	} else if _, err := tx.Exec(ctx, `update ext_security_test set stage = $2, concluded_at = case when $2 = 'concluded' then concluded_at else null end where element_id = $1`, el.ID, a.Ref); err != nil {
		return "", err
	}
	if a.Ref == StagePreparing {
		if err := s.buildChecklist(ctx, tx, el.ID); err != nil {
			return "", err
		}
	}
	return "", engine.ErrNoEffect
}

func (s *Service) guardOutcome(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	var outcome *string
	err := tx.QueryRow(ctx, `select outcome from ext_security_test where element_id = $1`, el.ID).Scan(&outcome)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if outcome == nil {
		return engine.InvalidCode("validation.sectest.outcome_required", "outcome", "registra l'esito del test prima di concluderlo")
	}
	return nil
}

func (s *Service) guardChecklist(ctx context.Context, tx pgx.Tx, el *engine.Element) error {
	var open int
	if err := tx.QueryRow(ctx, `select count(*) from security_test_checklist where test_element_id = $1 and not done`, el.ID).Scan(&open); err != nil {
		return err
	}
	if open > 0 {
		return engine.InvalidParams("validation.sectest.checklist_open", "checklist", map[string]any{"count": open},
			"restano %d voci della lista di controllo da chiudere", open)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Letture

const openFinding = `f.stage in ('open','taken','in_progress')`

func (s *Service) briefs(ctx context.Context, tx pgx.Tx, actor engine.Actor, where string, args ...any) ([]Brief, error) {
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, e.title, coalesce(o.name, ''), coalesce(o.category, ''), x.kind, x.stage, x.external_ref, x.provider,
			x.application_ids::text[], x.project_element_id::text, x.window_from, x.window_to, x.outcome, x.concluded_at,
			(select count(*) from findings f where f.tenant_id = x.tenant_id and f.security_test_element_id = x.element_id and `+openFinding+`),
			(select count(*) filter (where c.done) from security_test_checklist c where c.tenant_id = x.tenant_id and c.test_element_id = x.element_id),
			(select count(*) from security_test_checklist c where c.tenant_id = x.tenant_id and c.test_element_id = x.element_id),
			(select count(*) from security_test_checklist c where c.tenant_id = x.tenant_id and c.test_element_id = x.element_id and not c.done and c.due_on < $1)
		from ext_security_test x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where `+where+` order by coalesce(x.window_from, x.concluded_at::date, e.created_at::date) desc, e.number desc`, append([]any{s.today()}, args...)...)
	if err != nil {
		return nil, err
	}
	type raw struct {
		b        Brief
		apps     []string
		proj     *string
		from, to *time.Time
		conc     *time.Time
		done, n  int
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (raw, error) {
		var x raw
		err := r.Scan(&x.b.ID, &x.b.Key, &x.b.Title, &x.b.State, &x.b.StateCategory, &x.b.Kind, &x.b.Stage, &x.b.ExternalRef, &x.b.Provider,
			&x.apps, &x.proj, &x.from, &x.to, &x.b.Outcome, &x.conc, &x.b.OpenFindings, &x.done, &x.n, &x.b.Late)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Brief, 0, len(list))
	for _, x := range list {
		b := x.b
		b.WindowFrom, b.WindowTo = day(x.from), day(x.to)
		b.Checklist = [2]int{x.done, x.n}
		if x.conc != nil {
			d := x.conc.In(rome()).Format(time.DateOnly)
			b.ConcludedAt = &d
		}
		b.Applications = []Ref{}
		for _, id := range x.apps {
			r, err := refOf(ctx, tx, id)
			if err != nil {
				return nil, err
			}
			b.Applications = append(b.Applications, r)
		}
		if x.proj != nil {
			r, err := refOf(ctx, tx, *x.proj)
			if err != nil {
				return nil, err
			}
			b.Project = &r
		}
		out = append(out, b)
	}
	return out, nil
}

func refOf(ctx context.Context, tx pgx.Tx, id string) (Ref, error) {
	var r Ref
	err := tx.QueryRow(ctx, `select e.id::text, e.ref, coalesce(a.code, ''), e.title from elements e
		left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id where e.id = $1`, id).Scan(&r.ID, &r.Key, &r.Code, &r.Title)
	return r, err
}

// ListFilter filtra l'elenco dei test.
type ListFilter struct {
	Application string
	Kind        string
	Stage       string
	Project     string
}

// List elenca i test, i più recenti per primi.
func (s *Service) List(ctx context.Context, tx pgx.Tx, actor engine.Actor, f ListFilter) ([]Brief, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	where, args := "true", []any{}
	if f.Kind != "" {
		args = append(args, f.Kind)
		where += fmt.Sprintf(" and x.kind = $%d", len(args)+1)
	}
	if f.Stage != "" {
		args = append(args, f.Stage)
		where += fmt.Sprintf(" and x.stage = $%d", len(args)+1)
	}
	if f.Application != "" {
		a, err := resolveApp(ctx, tx, f.Application)
		if err != nil {
			return nil, err
		}
		args = append(args, a.id)
		where += fmt.Sprintf(" and $%d::uuid = any(x.application_ids)", len(args)+1)
	}
	if f.Project != "" {
		p, err := s.eng.Get(ctx, tx, actor, f.Project)
		if err != nil {
			return nil, err
		}
		args = append(args, p.ID)
		where += fmt.Sprintf(" and x.project_element_id = $%d", len(args)+1)
	}
	return s.briefs(ctx, tx, actor, where, args...)
}

// View è il dettaglio del test.
func (s *Service) View(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	el, err := s.testElement(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	list, err := s.briefs(ctx, tx, actor, "x.element_id = $2", el.ID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.NotFound("ref", "", "test %q senza dati", ref)
	}
	v := &View{Brief: list[0], Versions: map[string]string{}, Owners: []Person{}, Testers: []Person{}, Findings: []FindingBrief{}, Facts: map[string]int{}}
	var raw []byte
	var created *string
	if err := tx.QueryRow(ctx, `select versions, scope, cost_band, report_url, created_by::text from ext_security_test where element_id = $1`, el.ID).
		Scan(&raw, &v.Scope, &v.CostBand, &v.ReportURL, &created); err != nil {
		return nil, err
	}
	if created != nil {
		v.CreatedByID = *created
	}
	var byID map[string]string
	_ = json.Unmarshal(raw, &byID)
	for _, a := range v.Applications {
		if ver := byID[a.ID]; ver != "" {
			key := a.Code
			if key == "" {
				key = a.Key
			}
			v.Versions[key] = ver
		}
	}
	for role, dst := range map[string]*[]Person{RoleOwner: &v.Owners, RoleTest: &v.Testers} {
		rows, err := tx.Query(ctx, `select m.id::text, m.display_name from role_assignments sh
			join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
			join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id where sh.element_id = $1 and r.key = $2 order by m.display_name`, el.ID, role)
		if err != nil {
			return nil, err
		}
		if *dst, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Person, error) {
			var p Person
			return p, r.Scan(&p.ID, &p.Name)
		}); err != nil {
			return nil, err
		}
	}
	if v.Items, err = s.checklist(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if v.Findings, err = s.findingsOf(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	c, err := s.counts(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	v.Facts = c
	if err := tx.QueryRow(ctx, `select count(*) from requirement_verifications where evidence_element_id = $1 and collector = $2 and outcome = 'verified'`, el.ID, Collector).
		Scan(&v.Verified); err != nil {
		return nil, err
	}
	owner, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleOwner})
	if err != nil {
		return nil, err
	}
	locked := v.Stage == StageCancelled
	v.Can = Can{Edit: canManage(actor) && !locked, Findings: canSecure(actor) && !locked, Verify: (owner || canSecure(actor)) && v.Stage == StageConcluded,
		Configure: canConfigure(actor)}
	return v, nil
}

func (s *Service) findingsOf(ctx context.Context, tx pgx.Tx, testID string) ([]FindingBrief, error) {
	rows, err := tx.Query(ctx, `select f.id::text, coalesce(f.cve, ''), coalesce(f.package, ''), f.severity, f.stage, `+openFinding+`, ae.ref,
			coalesce((select array_agg(r.ref order by r.ref) from elements r where r.id = any(f.requirement_ids)), '{}')
		from findings f join elements ae on ae.tenant_id = f.tenant_id and ae.id = f.application_element_id
		where f.security_test_element_id = $1 order by f.cve, f.id`, testID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (FindingBrief, error) {
		var x FindingBrief
		err := r.Scan(&x.ID, &x.Reference, &x.Title, &x.Severity, &x.Stage, &x.Open, &x.Application, &x.Requirements)
		return x, err
	})
}

// counts sono i numeri del test che i fatti e il gate leggono.
func (s *Service) counts(ctx context.Context, tx pgx.Tx, testID string) (map[string]int, error) {
	out := map[string]int{}
	err := tx.QueryRow(ctx, `select
		(select count(*) from security_test_checklist where test_element_id = $1 and not done),
		(select count(*) from security_test_checklist where test_element_id = $1 and not done and due_on < $2),
		count(*) filter (where `+openFinding+`),
		count(*) filter (where `+openFinding+` and f.severity = 'critical'),
		count(*) filter (where `+openFinding+` and f.severity = 'high')
		from findings f where f.security_test_element_id = $1`, testID, s.today()).
		Scan(out2(out, "open_checklists"), out2(out, "late_checklists"), out2(out, "open_findings"), out2(out, "open_critical_findings"), out2(out, "open_high_findings"))
	return out, err
}

type intSink struct {
	m map[string]int
	k string
}

func (i *intSink) Scan(src any) error {
	switch v := src.(type) {
	case int64:
		i.m[i.k] = int(v)
	case nil:
		i.m[i.k] = 0
	default:
		return fmt.Errorf("numero atteso, trovato %T", src)
	}
	return nil
}

func out2(m map[string]int, k string) *intSink { return &intSink{m, k} }
