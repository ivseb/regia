package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Anteprima "prova il profilo su un repository": legge da GitHub come farebbe la
// sincronizzazione, con lo stesso codice, ma non salva nulla e non tocca i cursori.

// PreviewInput sceglie repository e profilo.
type PreviewInput struct {
	// Repository: org/nome, oppure l'id di un repository scoperto.
	Repository string `json:"repository"`
	// Definition è un profilo non ancora salvato (editor); altrimenti ProfileID, altrimenti
	// il profilo dell'integrazione.
	Definition json.RawMessage `json:"definition"`
	ProfileID  string          `json:"profile_id"`
	// Tag di una Release precisa; vuoto = l'ultima che il profilo legge.
	Tag string `json:"tag"`
}

// PreviewSBOM riassume l'SBOM (il documento intero non si mostra).
type PreviewSBOM struct {
	Format     string `json:"format"`
	Components int    `json:"components"`
	Bytes      int    `json:"bytes"`
}

// PreviewVulns riassume il report delle vulnerabilità.
type PreviewVulns struct {
	Scanner string                   `json:"scanner"`
	Total   int                      `json:"total"`
	Summary contract.VulnSummary     `json:"summary"`
	Sample  []contract.Vulnerability `json:"sample"`
}

// PreviewOutput è ciò che la sincronizzazione estrarrebbe.
type PreviewOutput struct {
	Repository  string                `json:"repository"`
	Service     contract.Service      `json:"service"`
	Associated  bool                  `json:"associated"`
	Profile     string                `json:"profile"`
	ReleaseTag  string                `json:"release_tag,omitempty"`
	Assets      []string              `json:"assets"`
	AssetsRead  []string              `json:"assets_read"`
	Release     *contract.Release     `json:"release"`
	SBOM        *PreviewSBOM          `json:"sbom"`
	Vulns       *PreviewVulns         `json:"vulnerabilities"`
	CheckRun    *contract.CheckRun    `json:"check_run"`
	CheckReady  bool                  `json:"check_ready"`
	Deployments []contract.Deployment `json:"deployments"`
	GitOps      []contract.Deployment `json:"gitops"`
	Warnings    []string              `json:"warnings"`
	Requests    int                   `json:"requests"`
}

// previewPass è lo stato condiviso dai passi dell'anteprima: ciò che si prova e ciò che si è già raccolto.
type previewPass struct {
	out  *PreviewOutput
	it   *Integration
	def  *profile.Definition
	repo *repoRow
	cl   *ghapi.Client
	svc  contract.Service
	tag  string
}

// fail trasforma in errore solo ciò che ferma l'anteprima (limite di velocità, interruzione); il resto è un avviso.
func (p *previewPass) fail(ctx context.Context, what string, err error) error {
	if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
		return &Error{Status: 503, Code: "github.unavailable", Msg: err.Error()}
	}
	p.out.Warnings = append(p.out.Warnings, what+": "+err.Error())
	return nil
}

// previewLoad legge integrazione, profilo da provare e repository scelto, in sola lettura.
func (s *Service) previewLoad(ctx context.Context, a Actor, integrationID string, in PreviewInput, out *PreviewOutput) (*Integration, secrets, *profile.Definition, *repoRow, error) {
	var it *Integration
	var sec secrets
	var def *profile.Definition
	var repo *repoRow
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if it, sec, err = s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		switch {
		case len(bytes.TrimSpace(in.Definition)) > 0 && string(bytes.TrimSpace(in.Definition)) != "null":
			d, ps := ValidateDefinition(in.Definition)
			if len(ps) > 0 {
				return profileInvalid(ps)
			}
			def, out.Profile = d, "bozza dell'editor (non salvata)"
		case in.ProfileID != "":
			p, err := s.profileByID(ctx, tx, in.ProfileID)
			if err != nil {
				return err
			}
			if def, err = profile.Parse(p.Definition); err != nil {
				return err
			}
			out.Profile = fmt.Sprintf("«%s» versione %d", p.Name, p.Version)
		default:
			var v int
			if def, v, err = definitionFor(ctx, tx, it.Config.ProfileID); err != nil {
				return err
			}
			if def != nil {
				out.Profile = fmt.Sprintf("«%s» versione %d (dell'integrazione)", sqlval.Deref(it.ProfileName), v)
			} else {
				out.Profile = "nessun profilo: solo i dati base delle Release (tag, data, autore)"
			}
		}
		list, err := liveRepos(ctx, tx, integrationID)
		if err != nil {
			return err
		}
		want := strings.TrimSpace(in.Repository)
		for i := range list {
			r := list[i]
			if r.ID == want || strings.EqualFold(r.FullName, want) {
				repo = &r
			}
		}
		return nil
	})
	return it, sec, def, repo, err
}

// Preview prova un profilo su un repository senza salvare.
func (s *Service) Preview(ctx context.Context, a Actor, integrationID string, in PreviewInput) (*PreviewOutput, error) {
	out := &PreviewOutput{Assets: []string{}, AssetsRead: []string{}, Deployments: []contract.Deployment{}, GitOps: []contract.Deployment{}, Warnings: []string{}}
	it, sec, def, repo, err := s.previewLoad(ctx, a, integrationID, in, out)
	if err != nil {
		return nil, err
	}
	if repo == nil {
		return nil, invalid("repository", "scegli un repository scoperto dell'integrazione")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cl, err := s.client(integrationID, it.Config, sec)
	if err != nil {
		return nil, &Error{Status: 422, Code: "integration.config", Msg: err.Error()}
	}
	defer func() { out.Requests = cl.Requests() }()
	out.Repository = repo.FullName
	out.Associated = repo.Status == "confirmed"
	if !out.Associated {
		out.Warnings = append(out.Warnings, "il repository non è ancora associato a un'applicazione: la sincronizzazione lo salterebbe")
	}
	svc := repo.service()
	out.Service = svc
	if !repo.syncEnabled() {
		return out, nil
	}
	if !repo.Role.Versions() && in.Tag != "" {
		return nil, unsupportedVersion(ctx)
	}
	p := &previewPass{out: out, it: it, def: def, repo: repo, cl: cl, svc: svc, tag: in.Tag}
	if err := s.previewRelease(ctx, p); err != nil {
		return nil, err
	}
	if err := s.previewDeploymentsAndChecks(ctx, p); err != nil {
		return nil, err
	}
	// Repository GitOps: i deploy di questo servizio.
	if !repo.Role.Application() {
		return out, nil
	}
	if err := s.previewGitOps(ctx, p); err != nil {
		return nil, err
	}
	return out, nil
}

// previewRelease sceglie la Release da provare e ne mostra gli allegati letti e riassunti.
func (s *Service) previewRelease(ctx context.Context, p *previewPass) error {
	rel, err := s.previewPickRelease(ctx, p)
	if err != nil {
		return err
	}
	if rel == nil && p.tag == "" && p.repo.Role.Versions() {
		p.out.Warnings = append(p.out.Warnings, "nessuna Release letta dal profilo in questo repository")
	}
	if rel != nil {
		return s.previewReadRelease(ctx, p, rel)
	}
	return nil
}

// previewPickRelease prende la Release del tag richiesto, o l'ultima che il profilo legge.
func (s *Service) previewPickRelease(ctx context.Context, p *previewPass) (*ghapi.Release, error) {
	var rel *ghapi.Release
	if !p.repo.Role.Versions() && len(p.def.AssetNames()) == 0 {
		return nil, nil
	}
	if p.tag != "" {
		r, err := p.cl.ReleaseByTag(ctx, p.repo.FullName, p.tag)
		if err != nil {
			return nil, p.fail(ctx, "Release "+p.tag, err)
		}
		return r, nil
	}
	if err := p.cl.Releases(ctx, p.repo.FullName, 2, func(r ghapi.Release) (bool, error) {
		if r.Draft || !p.def.AcceptsRepoTag(p.repo.FullName, r.TagName, r.Prerelease) {
			return false, nil
		}
		rel = &r
		return true, nil
	}); err != nil {
		return rel, p.fail(ctx, "Release", err)
	}
	return rel, nil
}

// previewReadRelease scarica gli allegati della Release e ne riporta rilascio, SBOM e vulnerabilità.
func (s *Service) previewReadRelease(ctx context.Context, p *previewPass, rel *ghapi.Release) error {
	out, repo, def := p.out, p.repo, p.def
	if repo.Role.Versions() {
		out.ReleaseTag = rel.TagName
	}
	for _, a := range rel.Assets {
		out.Assets = append(out.Assets, a.Name)
	}
	ro, _, err := s.readRelease(ctx, p.cl, def, p.svc, repo.FullName, *rel, p.it.Config.ReleaseEnvironment)
	if err != nil {
		return p.fail(ctx, "Release "+rel.TagName, err)
	}
	r := ro.Release
	if repo.Role.Versions() {
		repo.separateVersion(&r)
		out.Release = &r
	}
	out.Warnings = append(out.Warnings, ro.Warnings...)
	for _, n := range def.AssetNames() {
		for _, a := range rel.Assets {
			if a.Name == n {
				out.AssetsRead = append(out.AssetsRead, n)
			}
		}
	}
	if ro.SBOM != nil {
		out.SBOM = &PreviewSBOM{Format: ro.SBOM.Format, Components: profile.SBOMComponents(ro.SBOM.Document), Bytes: len(ro.SBOM.Document)}
	}
	if ro.Vulns != nil {
		pv := &PreviewVulns{Scanner: ro.Vulns.Scanner, Total: len(ro.Vulns.Vulnerabilities), Summary: profile.Summarize(ro.Vulns.Vulnerabilities),
			Sample: ro.Vulns.Vulnerabilities}
		if len(pv.Sample) > 10 {
			pv.Sample = pv.Sample[:10]
		}
		if pv.Sample == nil {
			pv.Sample = []contract.Vulnerability{}
		}
		out.Vulns = pv
	}
	return nil
}

// previewDeploymentsAndChecks legge deployment e check run con lo stesso codice della sincronizzazione.
func (s *Service) previewDeploymentsAndChecks(ctx context.Context, p *previewPass) error {
	out, it := p.out, p.it
	in2 := &syncInput{it: it, def: p.def, verdict: it.Config.VerdictCheck, env: it.Config.ReleaseEnvironment}
	objs, _, warns, err := s.syncRepo(ctx, p.cl, in2, repoRow{Repository: p.repo.Repository}, Scope{Deployments: true, Checks: true, Full: true})
	out.Warnings = append(out.Warnings, warns...)
	if err != nil {
		if e := p.fail(ctx, "lettura", err); e != nil {
			return e
		}
	}
	if len(objs.deployments) > 0 {
		d := objs.deployments
		if len(d) > 10 {
			d = d[len(d)-10:]
		}
		out.Deployments = d
	}
	if objs.checkRun != nil {
		out.CheckRun, out.CheckReady = objs.checkRun, true
	} else if err == nil {
		out.Warnings = append(out.Warnings, "check run dell'ultimo commit non ancora conclusi, o assenti: nessun esito")
	}
	return nil
}

// previewGitOps legge nei repository GitOps i deploy del servizio provato.
func (s *Service) previewGitOps(ctx context.Context, p *previewPass) error {
	out, def := p.out, p.def
	gitRepos := p.it.Config.GitOpsRepositories
	if len(gitRepos) == 0 && def != nil && def.GitOps != nil {
		gitRepos = def.GitOps.Repositories
	}
	if len(gitRepos) > 0 && (def == nil || def.GitOps == nil) {
		out.Warnings = append(out.Warnings, "per leggere i repository GitOps serve un profilo con la sezione gitops")
	} else if len(gitRepos) > 0 {
		only := newServiceIndex([]repoRow{{Repository: p.repo.Repository}})
		for _, g := range gitRepos {
			deps, _, warns, err := s.syncGitOps(ctx, p.cl, def.GitOps, g, gitopsCursor{}, true, only)
			for _, w := range warns {
				if !strings.Contains(w, "senza repository associato") {
					out.Warnings = append(out.Warnings, g+": "+w)
				}
			}
			if err != nil {
				if e := p.fail(ctx, "GitOps "+g, err); e != nil {
					return e
				}
				continue
			}
			out.GitOps = append(out.GitOps, deps...)
		}
		if len(out.GitOps) == 0 {
			out.Warnings = append(out.Warnings, "nessun ambiente del repository GitOps nomina il servizio "+p.svc.Name)
		}
	}
	return nil
}
