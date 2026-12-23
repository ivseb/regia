package devboard

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/devboardsql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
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
	Ignored  bool    `json:"ignored"`
	URL      *string `json:"url"`
	Exposure string  `json:"exposure"` // la più aperta fra gli indirizzi: "" non detto | internet | restricted | internal | isolated
	// Addresses sono tutti gli indirizzi a cui risponde; url è il primo.
	Addresses  []Address `json:"addresses"`
	PlatformID *string   `json:"platform_id"`
	Platform   *string   `json:"platform"`
	// PlatformSaid è "pipeline" se l'ha detta un rilascio; DeclaredAt è quando la pipeline ha parlato l'ultima volta.
	PlatformSaid string     `json:"platform_said"`
	DeclaredAt   *time.Time `json:"declared_at"`
	Note         string     `json:"note"`
	Version      string     `json:"version"`
	Since        time.Time  `json:"since"`
	Source       string     `json:"source"` // gitops | pipeline | manual | release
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

// maxInstallations: oltre, l'elenco si tronca (e lo dice).
const maxInstallations = 500

func loadInstallations(ctx context.Context, tx pgx.Tx, p devboardsql.InstallationsReadParams) ([]Installation, error) {
	p.Max = maxInstallations + 1
	rows, err := devboardsql.New(tx).InstallationsRead(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Installation, len(rows))
	for i, r := range rows {
		out[i] = Installation{ID: r.ID, ServiceID: r.ServiceID, Service: r.Service, AppRef: r.AppRef, App: r.App, AppOrigin: r.AppOrigin, Team: r.Team,
			Environment: r.Environment, Production: r.IsProduction, Ignored: r.Ignored, URL: r.Url, Exposure: r.Exposure, Note: r.Note,
			PlatformID: sqlval.OptionalString(r.PlatformID), Platform: r.Platform, PlatformSaid: r.PlatformSaid, Version: r.Version, Since: r.StartedAt.UTC(), Source: r.Source,
			ReleaseID: sqlval.OptionalString(r.ReleaseID), Change: r.Change, RequestedBy: sqlval.OptionalString(r.RequestedBy),
			ApprovedBy: sqlval.OptionalString(r.ApprovedBy), RetiredAt: r.RetiredAt, RetiredBy: r.RetiredBy, RetiredNote: r.RetiredNote}
		if r.DeclaredAt.Valid {
			out[i].DeclaredAt = &r.DeclaredAt.Time
		}
		if r.ApprovedAt.Valid {
			out[i].ApprovedAt = &r.ApprovedAt.Time
		}
		if err := json.Unmarshal(r.Addresses, &out[i].Addresses); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Installations elenca le installazioni dei servizi attivi di un'applicazione, le dismesse in fondo.
func (s *Service) Installations(ctx context.Context, tx pgx.Tx, actor engine.Actor, application string) (*InstallationList, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	id, _, _, typ, err := vulns.ElementRef(ctx, tx, application)
	if err != nil {
		return nil, err
	}
	if typ != architecture.AppType {
		return nil, engine.ErrNotFound
	}
	out := &InstallationList{CanManage: plan.CanManageReleases(actor), Grantors: []string{}}
	if out.Items, err = loadInstallations(ctx, tx, devboardsql.InstallationsReadParams{Application: id, Active: true, Retired: true}); err != nil {
		return nil, err
	}
	if !out.CanManage {
		out.Grantors, err = plan.Grantors(ctx, tx)
	}
	return out, err
}

// InstallationFilter sono i filtri dell'elenco di tutte le installazioni.
type InstallationFilter struct {
	Team, Origin, Env string
	Q                 string // applicazione, servizio, indirizzo o versione
	Exposure          string // internet | restricted | internal | isolated | none (non indicata); vuoto: tutte
	Platform          string // id di una piattaforma, o none; vuoto: tutte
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
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	out := &InstallationPage{CanManage: plan.CanManageReleases(actor)}
	var err error
	if out.Envs, err = devboardsql.New(tx).InstallationEnvironments(ctx); err != nil {
		return nil, err
	}
	origin := strings.TrimSpace(fl.Origin)
	if origin != "internal" && origin != "third_party" {
		origin = ""
	}
	where := devboardsql.InstallationsReadParams{Active: true, Readable: true, Team: fl.Team, Origin: origin, Environment: fl.Env, Exposure: fl.Exposure,
		Platform: fl.Platform, Retired: fl.Retired, Q: strings.ToLower(strings.TrimSpace(fl.Q))}
	if out.Items, err = loadInstallations(ctx, tx, where); err != nil {
		return nil, err
	}
	if out.Truncated = len(out.Items) > maxInstallations; out.Truncated {
		out.Items = out.Items[:maxInstallations]
	}
	return out, nil
}

// InstallationInput sono i dettagli di un'installazione; i campi assenti non cambiano.
type InstallationInput struct {
	// URL ed Exposure descrivono il primo indirizzo; Addresses li sostituisce tutti.
	URL       *string    `json:"url"`
	Exposure  *string    `json:"exposure"`
	Addresses *[]Address `json:"addresses"`
	// PlatformID: vuoto toglie la piattaforma.
	PlatformID *string `json:"platform_id"`
	Note       *string `json:"note"`
	// Retired: true la dismette (Reason obbligatorio), false la riattiva.
	Retired *bool  `json:"retired"`
	Reason  string `json:"reason"`
	// FillExposure dice da dove si raggiungono gli indirizzi che ancora non lo dicono; non tocca gli altri.
	FillExposure string `json:"-"`
}

// UpdateInstallation cambia i dettagli di un'installazione, la dismette («qui non gira più») o la riattiva.
func (s *Service) UpdateInstallation(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in InstallationInput) (*Installation, error) {
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	q := devboardsql.New(tx)
	lock, err := q.InstallationLock(ctx, id)
	serviceID, retired := lock.ServiceID, lock.Retired
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// Prima di scrivere: l'installazione di un servizio riservato non visibile non esiste.
	if err := core.ServiceReadable(ctx, tx, serviceID); err != nil {
		return nil, err
	}
	if err := describe(ctx, tx, actor, id, lock, in); err != nil {
		return nil, err
	}
	if in.Retired != nil && *in.Retired != retired {
		reason := core.Clip(in.Reason, 2000)
		action := "devsecops.installation.restore"
		if *in.Retired {
			if reason == "" {
				return nil, engine.Required("reason", "scrivi perché qui non gira più")
			}
			action = "devsecops.installation.retire"
			now := s.NowUTC()
			err = q.InstallationRetire(ctx, devboardsql.InstallationRetireParams{ID: id, RetiredAt: &now, RetiredBy: sqlval.OptionalString(actor.MemberID), RetiredNote: reason})
		} else {
			err = q.InstallationRestore(ctx, id)
		}
		if err != nil {
			return nil, err
		}
		if err := core.AuditEvent(ctx, tx, actor, action, "installation", id, map[string]any{"service": serviceID, "reason": reason}); err != nil {
			return nil, err
		}
	}
	return s.installationAfter(ctx, tx, devboardsql.InstallationsReadParams{ID: id, Service: serviceID, Retired: true})
}

// installationAfter riallinea le vulnerabilità del servizio (può essere cambiata la versione seguita, o
// la scadenza per l'esposizione) e restituisce l'installazione.
func (s *Service) installationAfter(ctx context.Context, tx pgx.Tx, where devboardsql.InstallationsReadParams) (*Installation, error) {
	if err := s.RefreshFindings(ctx, tx, where.Service); err != nil {
		return nil, err
	}
	list, err := loadInstallations(ctx, tx, where)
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
	if !plan.CanManageReleases(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.check(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Environment) == "" {
		return nil, engine.Required("environment", "serve l'ambiente")
	}
	at := s.NowUTC()
	if in.At != nil {
		if in.At.After(at.Add(time.Minute)) {
			return nil, engine.InvalidValue("at", "la data è nel futuro")
		}
		at = in.At.UTC()
	}
	name, err := devboardsql.New(tx).InstallationServiceName(ctx, strings.TrimSpace(in.Service))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("service", "service", "servizio inesistente: %s", in.Service)
	}
	if err != nil {
		return nil, err
	}
	rc, err := s.ReceiveDeployment(ctx, tx, actor, contract.Deployment{Service: contract.Service{Name: name}, Environment: in.Environment, Version: in.Version,
		Status: "succeeded", At: at, Source: "manual"})
	if err != nil {
		return nil, err
	}
	which := devboardsql.InstallationsReadParams{Service: rc.ServiceID, Environment: rc.Environment, Retired: true}
	if in.describes() {
		list, err := loadInstallations(ctx, tx, which)
		if err != nil {
			return nil, err
		}
		if len(list) > 0 {
			in.Retired = nil
			return s.UpdateInstallation(ctx, tx, actor, list[0].ID, in.InstallationInput)
		}
	}
	return s.installationAfter(ctx, tx, which)
}
