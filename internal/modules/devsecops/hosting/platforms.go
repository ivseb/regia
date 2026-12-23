package hosting

import (
	"cmp"
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/hostingsql"
)

// Valori ammessi di una piattaforma.
var (
	PlatformKinds = []string{"openshift", "kubernetes", "vm", "physical", "cloud_service", "saas", "other"}
	Providers     = []string{"", "on_premises", "aws", "azure", "google", "proxmox", "vmware", "supplier", "other"}
	Patchers      = []string{"", "us", "provider"}
)

// PlatformInput descrive una piattaforma.
type PlatformInput struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Provider     string `json:"provider"`
	Location     string `json:"location"`
	PatchedBy    string `json:"patched_by"` // us | provider | "" non detto
	TeamID       string `json:"team_id"`
	EndOfSupport string `json:"end_of_support"` // AAAA-MM-GG
	Note         string `json:"note"`
}

// Platform è una piattaforma con ciò che ci gira.
type Platform struct {
	ID string `json:"id"`
	PlatformInput
	Team          string `json:"team"`
	Installations int    `json:"installations"`
	Applications  int    `json:"applications"`
	Open          int    `json:"open"` // applicazioni con qualcosa di aperto a Internet
	// Aliases sono gli altri nomi con cui la chiamano le pipeline; FromPipeline: è nata da un rilascio e nessuno l'ha
	// ancora descritta.
	Aliases      []string `json:"aliases"`
	FromPipeline bool     `json:"from_pipeline"`
}

// PlatformList è l'elenco delle piattaforme.
type PlatformList struct {
	Items     []Platform `json:"items"`
	CanManage bool       `json:"can_manage"`
}

// Platforms elenca le piattaforme in uso.
func (s *Service) Platforms(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*PlatformList, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	rows, err := hostingsql.New(tx).Platforms(ctx)
	if err != nil {
		return nil, err
	}
	out := &PlatformList{Items: make([]Platform, len(rows)), CanManage: describes(actor)}
	for i, r := range rows {
		out.Items[i] = Platform{ID: r.ID, Team: r.Team, Installations: int(r.Installations), Applications: int(r.Applications), Open: int(r.OpenApplications),
			Aliases: r.Aliases, FromPipeline: r.FromPipeline,
			PlatformInput: PlatformInput{Name: r.Name, Kind: r.Kind, Provider: r.Provider, Location: r.Location, PatchedBy: r.PatchedBy, TeamID: r.TeamID,
				EndOfSupport: dayText(r.EndOfSupport), Note: r.Note}}
	}
	return out, nil
}

// SavePlatform crea una piattaforma (id vuoto) o la cambia.
func (s *Service) SavePlatform(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in PlatformInput) (string, error) {
	if !describes(actor) {
		return "", engine.ErrForbidden
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return "", err
	}
	in.Kind = cmp.Or(in.Kind, "other")
	if err := cmp.Or(oneOf("kind", in.Kind, PlatformKinds), oneOf("provider", in.Provider, Providers), oneOf("patched_by", in.PatchedBy, Patchers)); err != nil {
		return "", err
	}
	owner, err := team(ctx, tx, in.TeamID)
	if err != nil {
		return "", err
	}
	end, err := day("end_of_support", in.EndOfSupport)
	if err != nil {
		return "", err
	}
	q := hostingsql.New(tx)
	p := hostingsql.PlatformUpdateParams{ID: id, Name: name, Kind: in.Kind, Provider: in.Provider, Location: core.Clip(in.Location, 200), PatchedBy: in.PatchedBy,
		TeamID: owner, EndOfSupport: end, Note: core.Clip(in.Note, 2000)}
	action := "devsecops.platform.update"
	if id == "" {
		action = "devsecops.platform.create"
		id, err = q.PlatformInsert(ctx, hostingsql.PlatformInsertParams{Name: p.Name, Kind: p.Kind, Provider: p.Provider, Location: p.Location, PatchedBy: p.PatchedBy,
			TeamID: p.TeamID, EndOfSupport: p.EndOfSupport, Note: p.Note})
	} else {
		err = one(q.PlatformUpdate(ctx, p))
	}
	if err != nil {
		return "", duplicate(err, "c'è già una piattaforma con questo nome")
	}
	return id, core.AuditDeployPayload(ctx, tx, actor, action, "platform", id, platformAudit{Name: name, Kind: in.Kind, Provider: in.Provider,
		Location: p.Location, PatchedBy: in.PatchedBy, EndOfSupport: in.EndOfSupport})
}

// ArchivePlatform toglie una piattaforma dagli elenchi. Finché qualcosa ci gira non si può: prima si dice dove è andato.
func (s *Service) ArchivePlatform(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !describes(actor) {
		return engine.ErrForbidden
	}
	q := hostingsql.New(tx)
	n, err := q.PlatformInUse(ctx, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return engine.InvalidParam("validation.devsecops.platform_in_use", "platform", "count", int(n),
			"ci girano ancora %d installazioni: prima indica dove sono andate", n)
	}
	if err := one(q.PlatformArchive(ctx, id)); err != nil {
		return err
	}
	return core.AuditEvent(ctx, tx, actor, "devsecops.platform.archive", "platform", id, nil)
}

// MergeInput dice qual è la piattaforma vera.
type MergeInput struct {
	Into string `json:"into"`
}

// MergePlatform unisce due nomi della stessa piattaforma: ciò che gira su quella tolta, e le protezioni che ha davanti,
// passano all'altra. Le pipeline possono continuare a usare il nome di prima.
func (s *Service) MergePlatform(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in MergeInput) error {
	if !describes(actor) {
		return engine.ErrForbidden
	}
	q := hostingsql.New(tx)
	if err := one(q.PlatformAbsorb(ctx, hostingsql.PlatformAbsorbParams{ID: id, IntoID: in.Into})); err != nil {
		return err
	}
	moved, err := q.PlatformMoveInstallations(ctx, hostingsql.PlatformMoveInstallationsParams{ID: id, IntoID: in.Into})
	if err != nil {
		return err
	}
	if err := q.PlatformMoveProtections(ctx, hostingsql.PlatformMoveProtectionsParams{ID: id, IntoID: in.Into}); err != nil {
		return err
	}
	if err := one(q.PlatformArchive(ctx, id)); err != nil {
		return err
	}
	if err := core.AuditDeployPayload(ctx, tx, actor, "devsecops.platform.merge", "platform", id, mergeAudit{Into: in.Into, Installations: int(moved)}); err != nil {
		return err
	}
	return s.recompute(ctx, tx)
}

// one: la modifica doveva toccare una riga; se non l'ha trovata, non esiste.
func one(n int64, err error) error {
	if err == nil && n == 0 {
		return engine.ErrNotFound
	}
	return err
}
