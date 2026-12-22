package github

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/platform/db"
)

type prepared struct {
	pv      AdoptionPreview
	pol     *devsecops.AppPolicy
	it      *Integration
	sec     secrets
	appUUID string
}

// adoptionLoad è ciò che si legge dal database per preparare un'adozione.
type adoptionLoad struct {
	spec     *profile.AdoptionSpec
	pol      *devsecops.AppPolicy
	it       *Integration
	sec      secrets
	repo     *AdoptionRepo
	profName string
	service  string
}

// loadAdoption risolve in sola lettura politica, repository, integrazione e profilo dell'adozione.
func (s *Service) loadAdoption(ctx context.Context, tenantID string, in AdoptionInput) (*adoptionLoad, error) {
	ld := &adoptionLoad{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if ld.pol, err = devsecops.PolicyFor(ctx, tx, in.ApplicationID); err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				return invalid("application_id", "applicazione inesistente")
			}
			return err
		}
		integrationID := in.IntegrationID
		if in.RepositoryID != "" {
			if !validID(in.RepositoryID) {
				return invalid("repository_id", "repository non valido")
			}
			r, svc, err := adoptionRepoByID(ctx, tx, in.RepositoryID)
			if err != nil {
				return err
			}
			ld.service = svc
			ld.repo = r
			integrationID = r.IntegrationID
		}
		profileID := in.ProfileID
		if integrationID != "" {
			if ld.it, ld.sec, err = s.load(ctx, tx, integrationID); err != nil {
				return err
			}
			if profileID == "" {
				profileID = ld.it.Config.ProfileID
			}
		}
		if profileID == "" {
			srcs, err := s.sources(ctx, tx)
			if err != nil {
				return err
			}
			if len(srcs) > 0 {
				profileID = srcs[0].ProfileID
			}
		}
		def, _, err := definitionFor(ctx, tx, profileID)
		if err != nil {
			return err
		}
		if def == nil || def.Adoption == nil || len(def.Adoption.Templates) == 0 {
			return ErrNoAdoption
		}
		ld.spec = def.Adoption
		ld.profName, err = githubsql.New(tx).PipelineProfileName(ctx, profileID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return ld, nil
}

// uncoveredControls dà i nomi dei controlli richiesti dalla politica che i modelli scelti non coprono.
func uncoveredControls(spec *profile.AdoptionSpec, tpls []profile.AdoptionTemplate, pol *devsecops.AppPolicy) []string {
	var required []string
	for _, c := range pol.Controls {
		if c.Mode != "off" {
			required = append(required, c.Key)
		}
	}
	var names []string
	for _, k := range spec.Uncovered(tpls, required) {
		name := k
		for _, c := range pol.Controls {
			if c.Key == k {
				name = c.Name
			}
		}
		names = append(names, name)
	}
	return names
}

// diffAdoptionFiles confronta ogni file generato con quello del repository; se una lettura
// fallisce lo segnala una volta e smette di leggere.
func (s *Service) diffAdoptionFiles(ctx context.Context, p *prepared, ld *adoptionLoad, files []profile.File) {
	repo, it := ld.repo, ld.it
	var cl *ghapi.Client
	if repo != nil && it != nil {
		var err error
		if cl, err = s.client(it.ID, it.Config, ld.sec); err != nil {
			p.pv.Warnings = append(p.pv.Warnings, "Il repository non si può leggere: "+err.Error())
		}
	}
	for _, f := range files {
		pf := PreviewFile{Path: f.Path, Status: "new", Content: f.Content}
		old := ""
		if cl != nil {
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			b, _, err := cl.FileOrNil(cctx, repo.FullName, f.Path, repo.DefaultBranch)
			cancel()
			if err != nil {
				p.pv.Warnings = append(p.pv.Warnings, fmt.Sprintf("Non riesco a leggere %s dal repository: %v", f.Path, err))
				cl = nil
			} else if b != nil {
				old = string(b)
				pf.Status = "changed"
				if old == f.Content {
					pf.Status = "unchanged"
				}
			}
		}
		pf.Diff, pf.Added, pf.Removed = profile.Diff(old, f.Content)
		p.pv.Files = append(p.pv.Files, pf)
	}
}

// prepare risolve profilo, repository e politica, genera i file e li confronta col repository.
func (s *Service) prepare(ctx context.Context, tenantID string, in AdoptionInput, needRepo bool) (*prepared, error) {
	if !validID(in.ApplicationID) {
		return nil, invalid("application_id", "applicazione non valida")
	}
	ld, err := s.loadAdoption(ctx, tenantID, in)
	if err != nil {
		return nil, err
	}
	pol, it, repo, spec := ld.pol, ld.it, ld.repo, ld.spec
	if !pol.Configured {
		return nil, ErrNoPolicy
	}
	if needRepo && repo == nil {
		return nil, ErrNeedRepo
	}
	tpls, err := spec.SelectTemplates(in.Templates)
	if err != nil {
		return nil, invalid("templates", err.Error())
	}
	keys := make([]string, len(tpls))
	for i, t := range tpls {
		keys[i] = t.Key
	}
	ri := profile.RenderInput{Application: pol.AppKey, Service: pol.AppKey, Class: pol.Class, PolicyVersion: pol.Version, Templates: keys, Params: in.Params, DefaultBranch: "main"}
	if repo != nil {
		ri.Repository, ri.DefaultBranch = repo.FullName, repo.DefaultBranch
		ri.Service = ld.service
	}
	for _, c := range pol.Controls {
		ri.Controls = append(ri.Controls, profile.ControlMode{Key: c.Key, Name: c.Name, Mode: c.Mode})
	}
	files, err := spec.Render(ri)
	if err != nil {
		return nil, invalid("params", err.Error())
	}
	p := &prepared{pol: pol, it: it, sec: ld.sec, appUUID: in.ApplicationID}
	p.pv = AdoptionPreview{Application: pol.AppKey + " · " + pol.AppName, Class: pol.Class, PolicyVersion: pol.Version, Controls: pol.Controls,
		Profile: ld.profName, Files: []PreviewFile{}, Warnings: []string{}, Uncovered: []string{}, service: ld.service, profileName: ld.profName}
	p.pv.Uncovered = append(p.pv.Uncovered, uncoveredControls(spec, tpls, pol)...)
	if repo != nil {
		p.pv.Repository, p.pv.DefaultBranch, p.pv.repoID, p.pv.integrationID = repo.FullName, repo.DefaultBranch, repo.ID, repo.IntegrationID
	}
	// Differenza col repository (se lo si può leggere).
	s.diffAdoptionFiles(ctx, p, ld, files)
	switch {
	case it == nil || repo == nil:
		p.pv.CanOpenReason = "Scegli un repository collegato a un'integrazione GitHub per aprire la pull request; altrimenti scarica i file."
	default:
		can, reason := s.canOpenPR(ctx, tenantID, it.ID)
		p.pv.CanOpenPR = can == nil || *can
		p.pv.CanOpenReason = reason
	}
	return p, nil
}

// PreviewAdoption genera i file e ne mostra la differenza con il repository, senza scrivere.
func (s *Service) PreviewAdoption(ctx context.Context, tenantID string, in AdoptionInput) (*AdoptionPreview, error) {
	p, err := s.prepare(ctx, tenantID, in, false)
	if err != nil {
		return nil, err
	}
	return &p.pv, nil
}

// AdoptionFiles restituisce i file da scaricare.
func (s *Service) AdoptionFiles(ctx context.Context, tenantID string, in AdoptionInput) ([]profile.File, error) {
	p, err := s.prepare(ctx, tenantID, in, false)
	if err != nil {
		return nil, err
	}
	out := make([]profile.File, len(p.pv.Files))
	for i, f := range p.pv.Files {
		out[i] = profile.File{Path: f.Path, Content: f.Content}
	}
	return out, nil
}
