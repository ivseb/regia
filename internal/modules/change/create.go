package change

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// CreateInput è un change nuovo registrato in Regia (POST /api/v1/changes).
type CreateInput struct {
	Title string `json:"title"`
	// Class: Standard, Normale o Emergenza.
	Class string `json:"class"`
	// Applications: chiavi o codici delle applicazioni toccate.
	Applications []string `json:"applications"`
	// WindowStart e WindowEnd: data e ora RFC 3339.
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
	// Number: il numero di un altro sistema (facoltativo). Senza, il numero è la chiave dell'elemento (CHG-12).
	Number string `json:"number"`
	// Fields: gli altri campi del change per chiave (impatto, esposizione, rollback, istruzioni...).
	Fields map[string]any `json:"fields"`
}

// Create registra un change: elemento in «Registrato», riga nell'anagrafica dei rilasci e relazioni verso le
// applicazioni. Chi lo crea ne diventa il change manager; il responsabile dell'applicazione si copia
// dall'applicazione, se lì è assegnato.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CreateInput) (*View, error) {
	// Chi pianifica i rilasci (release manager) apre il change senza dover scrivere gli altri elementi.
	if !actor.Has("element.write") && !actor.Has(rbac.ReleaseManage) {
		return nil, engine.ErrForbidden
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return nil, engine.InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if err := s.ensureReady(ctx, tx); err != nil {
		return nil, err
	}
	apps := []string{}
	for _, ref := range in.Applications {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		a, err := s.eng.Get(ctx, tx, actor, ref)
		if err != nil {
			return nil, engine.NotFound("applications", "application", "applicazione %q inesistente", ref)
		}
		if a.TypeKey != "application" {
			return nil, engine.InvalidCode("validation.change.application", "applications", "%s non è un'applicazione", a.Key)
		}
		apps = append(apps, a.ID)
	}
	fields := map[string]any{}
	for k, v := range in.Fields {
		fields[k] = v
	}
	if in.Class != "" {
		fields[FieldClass] = in.Class
	}
	for k, v := range map[string]string{FieldWindowStart: in.WindowStart, FieldWindowEnd: in.WindowEnd} {
		if v = strings.TrimSpace(v); v != "" {
			if _, err := time.Parse(time.RFC3339, v); err != nil {
				return nil, engine.InvalidCode("validation.change.window", k, "data e ora non valide: formato RFC 3339, es. 2026-12-12T22:00:00+01:00")
			}
			fields[k] = v
		}
	}
	// Inizio e fine in ordine, come quando la finestra si scrive dalla scheda (plan.go).
	if a, b := fieldTime(&engine.Element{Fields: fields}, FieldWindowStart, nil), fieldTime(&engine.Element{Fields: fields}, FieldWindowEnd, nil); !a.IsZero() && !b.IsZero() && !b.After(a) {
		return nil, engine.InvalidCode("validation.change.window_order", FieldWindowEnd, "la fine della finestra deve venire dopo l'inizio")
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeKey, Title: in.Title, Fields: fields, DeferStart: true})
	if err != nil {
		return nil, err
	}
	number := strings.TrimSpace(in.Number)
	if number == "" {
		number = el.Key
	}
	if _, err := s.newRow(ctx, tx, el, number, in.Title); err != nil {
		return nil, err
	}
	if err := s.attachApplications(ctx, tx, el.ID, apps); err != nil {
		return nil, err
	}
	if actor.MemberID != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, el.ID, RoleChangeManager, actor.MemberID, "", false); err != nil {
			return nil, err
		}
	}
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, actor, el.ID)
}

// ReleaseRef è un deploy del change.
type ReleaseRef struct {
	Service     string    `json:"service"`
	Version     string    `json:"version"`
	Environment string    `json:"environment"`
	Production  bool      `json:"production"`
	Status      string    `json:"status"`
	At          time.Time `json:"at"`
}

// View è la scheda del change: il fascicolo, i rilasci collegati e le verifiche da registrare.
type View struct {
	Scope   *Scope   `json:"scope"`
	ID      string   `json:"id"`
	Number  string   `json:"number"`
	Aliases []string `json:"aliases"`
	*devsecops.ChangeFile
	Request          *devsecops.Ref `json:"request,omitempty"`
	Releases         []ReleaseRef   `json:"releases"`
	Checks           *Verifications `json:"checks"`
	InProduction     bool           `json:"in_production"`
	ObservationUntil *time.Time     `json:"observation_until,omitempty"`
	// CanPlanRelease: chi guarda pianifica i rilasci (release manager) e può farlo da qui, con il change già scritto.
	CanPlanRelease bool `json:"can_plan_release"`
	// Applications: le applicazioni toccate dal change («riguarda»), da proporre quando si pianifica il rilascio.
	Applications []AppRef `json:"applications"`
	// CanEditPlan: chi guarda può scrivere finestra e strategia di rollback (plan.go); PlanClosed dice perché no
	// se non lo può per la fase («phase») o per il ruolo («role»); PlanWho sono i nomi di chi lo compila.
	CanEditPlan bool     `json:"can_edit_plan"`
	PlanBlocked string   `json:"plan_blocked,omitempty"`
	PlanWho     []string `json:"plan_who"`
	// CanEditLinks: chi guarda può aggiungere e togliere le applicazioni toccate (management.go); CanLinkRequest:
	// può collegare il change a una richiesta (PATCH /devsecops/changes/{numero}).
	CanEditLinks   bool `json:"can_edit_links"`
	CanLinkRequest bool `json:"can_link_request"`
	// ExternalNumber: il numero non è la chiave di Regia (CHG-12): l'ha scritto una persona o arriva da un altro
	// sistema. Key è la chiave che il change ha in Regia.
	ExternalNumber bool `json:"external_number"`
}

// AppRef è un'applicazione toccata dal change.
type AppRef struct {
	Key   string `json:"key"`
	Code  string `json:"code"`
	Title string `json:"title"`
}

// View legge la scheda del change (per chiave, id o numero dell'anagrafica).
func (s *Service) View(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, error) {
	el, id, err := s.resolve(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	v := &View{ID: id, Releases: []ReleaseRef{}}
	var reqKey, reqTitle, reqState *string
	if err := tx.QueryRow(ctx, `select c.number, c.aliases, re.ref, re.title, ro.name from changes c
		left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
		left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
		where c.id = $1`, id).Scan(&v.Number, &v.Aliases, &reqKey, &reqTitle, &reqState); err != nil {
		return nil, err
	}
	if v.Aliases == nil {
		v.Aliases = []string{}
	}
	if reqKey != nil {
		v.Request = &devsecops.Ref{Key: *reqKey, Title: sqlval.Deref(reqTitle), State: sqlval.Deref(reqState)}
	}
	if v.ChangeFile, err = devsecops.LoadChangeFile(ctx, tx, id); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select sv.name, d.version, en.name, en.is_production, d.status, d.started_at
		from deployments d join environments en on en.tenant_id = d.tenant_id and en.id = d.environment_id
		left join services sv on sv.tenant_id = d.tenant_id and sv.id = d.service_id
		where d.change_id = $1 order by d.started_at desc limit 50`, id)
	if err != nil {
		return nil, err
	}
	if v.Releases, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReleaseRef, error) {
		var x ReleaseRef
		var svc *string
		err := r.Scan(&svc, &x.Version, &x.Environment, &x.Production, &x.Status, &x.At)
		x.Service = sqlval.Deref(svc)
		return x, err
	}); err != nil {
		return nil, err
	}
	ca, err := devsecops.ChangeAuthorizationByElement(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if at, err := s.productionAt(ctx, tx, ca); err != nil {
		return nil, err
	} else if at != nil {
		v.InProduction = true
		end := at.Add(time.Duration(observeDays(el)) * 24 * time.Hour)
		v.ObservationUntil = &end
	}
	v.CanPlanRelease = devsecops.CanManageReleases(actor)
	apps, err := tx.Query(ctx, `select e.ref, coalesce(a.code, ''), e.title from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
		join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null
		  and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		where r.source_id = $1 order by lower(e.title), e.id`, el.ID, RelConcerns)
	if err != nil {
		return nil, err
	}
	if v.Applications, err = pgx.CollectRows(apps, pgx.RowToStructByPos[AppRef]); err != nil {
		return nil, err
	}
	if v.Applications == nil {
		v.Applications = []AppRef{}
	}
	if v.Checks, err = s.verificationsOf(ctx, tx, actor, el, id); err != nil {
		return nil, err
	}
	ok, why, err := s.canEditPlan(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	v.CanEditPlan = ok
	if !ok {
		v.PlanBlocked = why
	}
	if v.PlanWho, err = s.planWho(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if v.CanEditLinks, err = s.canEditLinks(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	if v.CanLinkRequest, err = devsecops.CanLinkChangeRequest(ctx, tx, actor, id); err != nil {
		return nil, err
	}
	if v.Scope, err = s.scope(ctx, tx, actor, el, id); err != nil {
		return nil, err
	}
	v.ExternalNumber = !strings.EqualFold(v.Number, el.Key)
	return v, nil
}
