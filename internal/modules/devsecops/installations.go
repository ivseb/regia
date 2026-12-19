package devsecops

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/sqlval"
)

// Installazioni (migrazione 0301): un servizio in un ambiente, con indirizzo, esposizione e
// dismissione. Nasce col primo deploy riuscito, o la dichiara una persona. La versione che ci gira è
// quella dell'ultimo deploy riuscito dopo l'eventuale dismissione (vista deployments_live).

// Installation è un'installazione con la versione che ci gira; se è dismessa, l'ultima che ci girava.
type Installation struct {
	ID        string `json:"id"`
	ServiceID string `json:"service_id"`
	Service   string `json:"service"`
	// L'applicazione del servizio; nil se non è associato.
	AppRef      *string `json:"application_ref"`
	App         *string `json:"application"`
	AppOrigin   string  `json:"application_origin"` // internal | third_party
	Team        *string `json:"team"`
	Environment string  `json:"environment"`
	Production  bool    `json:"production"`
	// Ignored: l'ambiente è segnato «da ignorare», quindi non entra nella matrice né nei numeri.
	Ignored  bool      `json:"ignored"`
	URL      *string   `json:"url"`
	Exposure string    `json:"exposure"` // "" non detto | internal | internet
	Note     string    `json:"note"`
	Version  string    `json:"version"`
	Since    time.Time `json:"since"`
	Source   string    `json:"source"` // gitops | pipeline | manual | release
	// Il change e l'approvazione dell'arrivo: del deploy, altrimenti del rilascio della versione.
	ReleaseID   *string    `json:"release_id"`
	Change      *string    `json:"change"`
	RequestedBy *string    `json:"requested_by"`
	ApprovedBy  *string    `json:"approved_by"`
	ApprovedAt  *time.Time `json:"approved_at"`
	RetiredAt   *time.Time `json:"retired_at"`
	RetiredBy   *string    `json:"retired_by"`
	RetiredNote string     `json:"retired_note"`
}

// InstallationList è l'elenco di un'applicazione. CanManage: chi guarda può aggiungerle, descriverle
// e dismetterle (release manager o responsabile DevSecOps).
type InstallationList struct {
	Items     []Installation `json:"items"`
	CanManage bool           `json:"can_manage"`
	// Grantors: chi può concedere il ruolo, per chi non può gestire.
	Grantors []string `json:"grantors"`
}

const installationsSQL = `select i.id::text, sv.id::text, sv.name, ae.ref, ae.title, coalesce(a.origin, 'internal'), t.name, e.name, e.is_production, e.ignored, i.url, i.exposure, i.note,
		d.version, d.started_at, coalesce(d.source, 'pipeline'), rel.id::text, c.number,
		coalesce(d.requested_by, rel.requested_by), coalesce(d.approved_by, rel.approved_by), coalesce(d.approved_at, rel.approved_at),
		i.retired_at, m.display_name, i.retired_note
	from installations i
	join services sv on sv.tenant_id = i.tenant_id and sv.id = i.service_id
	left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id and ae.deleted_at is null
	left join ext_application a on a.tenant_id = ae.tenant_id and a.element_id = ae.id
	left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
	join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id
	join lateral (select * from deployments d where d.service_id = i.service_id and d.environment_id = i.environment_id
		and d.status in ('succeeded', 'running') order by d.started_at desc limit 1) d on true
	left join lateral (select r.* from releases r where r.service_id = d.service_id and lower(r.version) = lower(d.version)
		and (r.environment_id is null or r.environment_id = d.environment_id)
		order by (r.id = d.release_id) desc nulls last, (r.environment_id is not null) desc, r.released_at desc limit 1) rel on true
	left join changes c on c.tenant_id = i.tenant_id and c.id = coalesce(d.change_id, rel.change_id)
	left join members m on m.tenant_id = i.tenant_id and m.id = i.retired_by
	where `

// maxInstallations: oltre, l'elenco si tronca (e lo dice).
const maxInstallations = 500

func loadInstallations(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]Installation, error) {
	rows, err := tx.Query(ctx, installationsSQL+where+` order by (i.retired_at is not null), lower(ae.title) nulls last, e.ordinal desc, e.name, lower(sv.name)
		limit `+strconv.Itoa(maxInstallations+1), args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Installation, error) {
		var x Installation
		err := r.Scan(&x.ID, &x.ServiceID, &x.Service, &x.AppRef, &x.App, &x.AppOrigin, &x.Team, &x.Environment, &x.Production, &x.Ignored, &x.URL, &x.Exposure, &x.Note,
			&x.Version, &x.Since, &x.Source, &x.ReleaseID, &x.Change, &x.RequestedBy, &x.ApprovedBy, &x.ApprovedAt,
			&x.RetiredAt, &x.RetiredBy, &x.RetiredNote)
		x.Since = x.Since.UTC()
		return x, err
	})
}

// Installations elenca le installazioni dei servizi attivi di un'applicazione, le dismesse in fondo.
func (s *Service) Installations(ctx context.Context, tx pgx.Tx, actor engine.Actor, application string) (*InstallationList, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	id, _, _, typ, err := elementRef(ctx, tx, application)
	if err != nil {
		return nil, err
	}
	if typ != architecture.AppType {
		return nil, engine.ErrNotFound
	}
	out := &InstallationList{CanManage: CanManageReleases(actor), Grantors: []string{}}
	if out.Items, err = loadInstallations(ctx, tx, "sv.application_element_id = $1 and sv.archived_at is null", id); err != nil {
		return nil, err
	}
	if !out.CanManage {
		out.Grantors, err = grantors(ctx, tx)
	}
	return out, err
}

// InstallationFilter sono i filtri dell'elenco di tutte le installazioni.
type InstallationFilter struct {
	Team, Origin, Env string
	Q                 string // applicazione, servizio, indirizzo o versione
	Exposure          string // internal | internet | none (non indicata); vuoto: tutte
	Retired           bool   // anche le dismesse
}

// InstallationPage è l'elenco di tutta l'organizzazione (DevSecOps → Installazioni).
type InstallationPage struct {
	Items     []Installation `json:"items"`
	Envs      []string       `json:"envs"` // gli ambienti con almeno un'installazione, anche ignorati
	CanManage bool           `json:"can_manage"`
	Truncated bool           `json:"truncated"`
}

// AllInstallations elenca le installazioni dei servizi attivi che chi guarda può vedere.
func (s *Service) AllInstallations(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl InstallationFilter) (*InstallationPage, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	out := &InstallationPage{CanManage: CanManageReleases(actor)}
	rows, err := tx.Query(ctx, `select e.name from environments e where exists (select 1 from installations i
		where i.tenant_id = e.tenant_id and i.environment_id = e.id) order by e.ordinal desc, e.name`)
	if err != nil {
		return nil, err
	}
	if out.Envs, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, err
	}
	var args []any
	where := envServiceScope(fl.Team, "", fl.Origin, false, "", "", &args)
	arg := func(v string) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if q := strings.ToLower(strings.TrimSpace(fl.Q)); q != "" {
		where += " and position(" + arg(q) + "::text in lower(concat_ws(' ', sv.name, ae.title, ae.ref, i.url, d.version))) > 0"
	}
	if fl.Env != "" {
		where += " and lower(e.name) = lower(" + arg(fl.Env) + ")"
	}
	switch fl.Exposure {
	case "":
	case "none":
		where += " and i.exposure = ''"
	default:
		where += " and i.exposure = " + arg(fl.Exposure)
	}
	if !fl.Retired {
		where += " and i.retired_at is null"
	}
	if out.Items, err = loadInstallations(ctx, tx, where, args...); err != nil {
		return nil, err
	}
	if out.Truncated = len(out.Items) > maxInstallations; out.Truncated {
		out.Items = out.Items[:maxInstallations]
	}
	return out, nil
}

// markInstalled registra che il servizio gira nell'ambiente dall'istante at. Un'installazione dismessa
// torna attiva solo se il deploy è successivo alla dismissione: rileggere un deploy vecchio non la riapre.
func markInstalled(ctx context.Context, tx pgx.Tx, serviceID, envID string, at time.Time) error {
	_, err := tx.Exec(ctx, `insert into installations (tenant_id, service_id, environment_id, signal_at) values (app_tenant(), $1, $2, $3)
		on conflict (tenant_id, service_id, environment_id) do update
		set signal_at = greatest(installations.signal_at, $3),
			retired_at = case when installations.retired_at < $3 then null else installations.retired_at end,
			retired_by = case when installations.retired_at < $3 then null else installations.retired_by end,
			retired_note = case when installations.retired_at < $3 then '' else installations.retired_note end,
			updated_at = case when installations.retired_at < $3 then now() else installations.updated_at end`, serviceID, envID, at)
	return err
}

// InstallationInput sono i dettagli di un'installazione; i campi assenti non cambiano.
type InstallationInput struct {
	URL      *string `json:"url"`
	Exposure *string `json:"exposure"`
	Note     *string `json:"note"`
	// Retired: true la dismette (Reason obbligatorio), false la riattiva.
	Retired *bool  `json:"retired"`
	Reason  string `json:"reason"`
}

func (in *InstallationInput) check() error {
	if in.URL != nil {
		u := strings.TrimSpace(*in.URL)
		if u != "" && cleanURL(u) == "" {
			return engine.InvalidValue("url", "l'indirizzo deve cominciare con http:// o https://")
		}
		in.URL = &u
	}
	if in.Exposure != nil {
		switch *in.Exposure {
		case "", "internal", "internet":
		default:
			return engine.InvalidValue("exposure", "esposizione non ammessa (internal, internet o vuota)")
		}
	}
	if in.Note != nil {
		n := clip(*in.Note, 2000)
		in.Note = &n
	}
	return nil
}

// UpdateInstallation cambia i dettagli di un'installazione, la dismette («qui non gira più») o la riattiva.
func (s *Service) UpdateInstallation(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in InstallationInput) (*Installation, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	var serviceID string
	var retired bool
	err := tx.QueryRow(ctx, "select service_id::text, retired_at is not null from installations where id::text = $1 for update", id).Scan(&serviceID, &retired)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if in.URL != nil || in.Exposure != nil || in.Note != nil {
		var url any
		if in.URL != nil {
			url = *in.URL
		}
		if _, err := tx.Exec(ctx, `update installations set url = case when $2::text is null then url else nullif($2, '') end,
			exposure = coalesce($3, exposure), note = coalesce($4, note), updated_at = now() where id::text = $1`, id, url, in.Exposure, in.Note); err != nil {
			return nil, err
		}
		if err := auditEvent(ctx, tx, actor, "devsecops.installation.update", "installation", id, map[string]any{"url": in.URL, "exposure": in.Exposure, "note": in.Note}); err != nil {
			return nil, err
		}
	}
	if in.Retired != nil && *in.Retired != retired {
		reason := clip(in.Reason, 2000)
		action := "devsecops.installation.restore"
		if *in.Retired {
			if reason == "" {
				return nil, engine.Required("reason", "scrivi perché qui non gira più")
			}
			action = "devsecops.installation.retire"
			_, err = tx.Exec(ctx, "update installations set retired_at = $2, retired_by = $3, retired_note = $4, updated_at = now() where id::text = $1",
				id, s.now(), sqlval.NullableTrim(actor.MemberID), reason)
		} else {
			_, err = tx.Exec(ctx, "update installations set retired_at = null, retired_by = null, retired_note = '', updated_at = now() where id::text = $1", id)
		}
		if err != nil {
			return nil, err
		}
		if err := auditEvent(ctx, tx, actor, action, "installation", id, map[string]any{"service": serviceID, "reason": reason}); err != nil {
			return nil, err
		}
	}
	return s.installationAfter(ctx, tx, serviceID, "i.id::text = $1", id)
}

// installationAfter riallinea le vulnerabilità del servizio (può essere cambiata la versione seguita, o
// la scadenza per l'esposizione) e restituisce l'installazione.
func (s *Service) installationAfter(ctx context.Context, tx pgx.Tx, serviceID, where string, args ...any) (*Installation, error) {
	if err := s.refreshFindings(ctx, tx, serviceID); err != nil {
		return nil, err
	}
	list, err := loadInstallations(ctx, tx, where, args...)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// NewInstallation è un'installazione dichiarata a mano: un servizio che Regia conosce, un ambiente
// (nuovo o già noto) e la versione che ci gira.
type NewInstallation struct {
	Service     string     `json:"service"` // id o nome
	Environment string     `json:"environment"`
	Version     string     `json:"version"`
	At          *time.Time `json:"at"` // da quando; vuoto: adesso
	InstallationInput
}

// DeclareInstallation registra a mano dove gira un servizio: è un deploy riuscito di fonte «manual».
func (s *Service) DeclareInstallation(ctx context.Context, tx pgx.Tx, actor engine.Actor, in NewInstallation) (*Installation, error) {
	if !CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Environment) == "" {
		return nil, engine.Required("environment", "serve l'ambiente")
	}
	at := s.now()
	if in.At != nil {
		if in.At.After(at.Add(time.Minute)) {
			return nil, engine.InvalidValue("at", "la data è nel futuro")
		}
		at = in.At.UTC()
	}
	var name string
	err := tx.QueryRow(ctx, "select name from services where (id::text = $1 or lower(name) = lower($1)) and archived_at is null", strings.TrimSpace(in.Service)).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("service", "service", "servizio inesistente: %s", in.Service)
	}
	if err != nil {
		return nil, err
	}
	rc, err := s.ingestDeployment(ctx, tx, actor, contract.Deployment{Service: contract.Service{Name: name}, Environment: in.Environment, Version: in.Version,
		Status: "succeeded", At: at, Source: "manual"})
	if err != nil {
		return nil, err
	}
	const which = "i.service_id::text = $1 and lower(e.name) = lower($2)"
	if in.URL != nil || in.Exposure != nil || in.Note != nil {
		list, err := loadInstallations(ctx, tx, which, rc.ServiceID, rc.Environment)
		if err != nil {
			return nil, err
		}
		if len(list) > 0 {
			in.Retired = nil
			return s.UpdateInstallation(ctx, tx, actor, list[0].ID, in.InstallationInput)
		}
	}
	return s.installationAfter(ctx, tx, rc.ServiceID, which, rc.ServiceID, rc.Environment)
}
