package gitlab

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/gitlab/glapi"
	"regia/internal/modules/devsecops/connectors/gitlab/internal/gitlabsql"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Anteprima «prova il profilo su un progetto»: legge da GitLab come farebbe la
// sincronizzazione, con lo stesso codice, ma non salva nulla e non tocca i cursori. Ha la
// stessa forma dell'anteprima del connettore GitHub.

// PreviewInput sceglie progetto, profilo e tag.
type PreviewInput = ghconn.PreviewInput

// PreviewOutput è ciò che la sincronizzazione estrarrebbe.
type PreviewOutput = ghconn.PreviewOutput

// previewState è lo stato dell'anteprima: ciò che si carica dal database e l'esito che si costruisce.
type previewState struct {
	it   *Integration
	sec  secrets
	def  *profile.Definition
	proj *projectRow
	out  *PreviewOutput
}

// Preview prova un profilo su un progetto senza salvare.
func (s *Service) Preview(ctx context.Context, a Actor, integrationID string, in PreviewInput) (*PreviewOutput, error) {
	ps := &previewState{out: &PreviewOutput{Assets: []string{}, AssetsRead: []string{}, Deployments: []contract.Deployment{}, GitOps: []contract.Deployment{}, Warnings: []string{}}}
	out := ps.out
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		return s.previewLoad(ctx, tx, ps, integrationID, in)
	})
	if err != nil {
		return nil, err
	}
	if ps.proj == nil {
		return nil, invalid("repository", "scegli un progetto scoperto dell'integrazione")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	it, def, proj := ps.it, ps.def, ps.proj
	cl, err := s.client(it.Config, ps.sec)
	if err != nil {
		return nil, &Error{Status: 422, Code: "integration.config", Msg: err.Error()}
	}
	defer func() { out.Requests = cl.Requests() }()
	out.Repository = proj.FullName
	out.Associated = proj.Status == "confirmed"
	if !out.Associated {
		out.Warnings = append(out.Warnings, "il progetto non è ancora associato a un'applicazione: la sincronizzazione lo salterebbe")
	}
	svc := serviceOf(proj.Project)
	out.Service = svc
	if err := s.previewRelease(ctx, cl, ps, in, svc); err != nil {
		return nil, err
	}

	// Deployments e job della pipeline, con lo stesso codice della sincronizzazione.
	in2 := &syncInput{it: it, def: def, verdict: it.Config.VerdictCheck, env: it.Config.ReleaseEnvironment}
	objs, _, err := s.syncProject(ctx, cl, in2, *proj, Scope{Deployments: true, Checks: true, Full: true})
	out.Warnings = append(out.Warnings, objs.warnings...)
	if err != nil {
		if e := ps.fail(ctx, "lettura", err); e != nil {
			return nil, e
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
		out.Warnings = append(out.Warnings, "pipeline del branch "+proj.DefaultBranch+" non ancora conclusa, o assente: nessun esito")
	}
	if def != nil && def.GitOps != nil {
		out.Warnings = append(out.Warnings, "la sezione gitops del profilo non viene letta dal connettore GitLab: gli ambienti vengono da Environments e Deployments")
	}
	return out, nil
}

// fail trasforma in errore 503 i limiti di richieste e le chiusure del contesto; ogni altro
// errore diventa un avviso e la prova continua.
func (ps *previewState) fail(ctx context.Context, what string, err error) error {
	if _, ok := glapi.IsRateLimited(err); ok || ctx.Err() != nil {
		return &Error{Status: 503, Code: "gitlab.unavailable", Msg: err.Error()}
	}
	ps.out.Warnings = append(ps.out.Warnings, what+": "+err.Error())
	return nil
}

// previewLoad carica nella transazione integrazione, profilo da provare e progetto scelto.
func (s *Service) previewLoad(ctx context.Context, tx pgx.Tx, ps *previewState, integrationID string, in PreviewInput) error {
	var err error
	if ps.it, ps.sec, err = s.load(ctx, tx, integrationID); err != nil {
		return err
	}
	if err := s.previewProfile(ctx, tx, ps, in); err != nil {
		return err
	}
	rows, err := gitlabsql.New(tx).PresentProjects(ctx, integrationID)
	if err != nil {
		return err
	}
	want := strings.TrimSpace(in.Repository)
	for i := range rows {
		r := projectFromRow(gitlabsql.ProjectsRow(rows[i]))
		if r.ID == want || strings.EqualFold(r.FullName, want) || r.ExternalID == want {
			ps.proj = &r
		}
	}
	return nil
}

// previewProfile sceglie il profilo da provare: la bozza dell'editor, uno salvato o quello dell'integrazione.
func (s *Service) previewProfile(ctx context.Context, tx pgx.Tx, ps *previewState, in PreviewInput) error {
	var err error
	out := ps.out
	switch {
	case len(bytes.TrimSpace(in.Definition)) > 0 && string(bytes.TrimSpace(in.Definition)) != "null":
		d, probs := ghconn.ValidateDefinition(in.Definition)
		if len(probs) > 0 {
			return &Error{Status: 422, Code: "profile.invalid", Field: "definition", Msg: "profilo non valido: " + probs[0].String(), Problems: probs}
		}
		ps.def, out.Profile = d, "bozza dell'editor (non salvata)"
	case in.ProfileID != "":
		if !validID(in.ProfileID) {
			return invalid("profile_id", "profilo inesistente")
		}
		row, err := gitlabsql.New(tx).ProfileVersionDefinition(ctx, in.ProfileID)
		if err != nil {
			return invalid("profile_id", "profilo inesistente")
		}
		if ps.def, err = profile.Parse(row.Definition); err != nil {
			return err
		}
		out.Profile = fmt.Sprintf("«%s» versione %d", row.Name, row.CurrentVersion)
	default:
		var v int
		if ps.def, v, err = definitionFor(ctx, tx, ps.it.Config.ProfileID); err != nil {
			return err
		}
		if ps.def != nil {
			out.Profile = fmt.Sprintf("«%s» versione %d (dell'integrazione)", sqlval.Deref(ps.it.ProfileName), v)
		} else {
			out.Profile = "nessun profilo: solo i dati base delle Release (tag, data, autore)"
		}
	}
	return nil
}

// previewRelease sceglie la release da provare (quella del tag o la più recente letta dal profilo) e ne riporta l'esito.
func (s *Service) previewRelease(ctx context.Context, cl *glapi.Client, ps *previewState, in PreviewInput, svc contract.Service) error {
	out, def, it := ps.out, ps.def, ps.it
	pid := ps.proj.pid()
	var rel *glapi.Release
	if in.Tag != "" {
		r, err := cl.ReleaseByTag(ctx, pid, in.Tag)
		if err != nil {
			if e := ps.fail(ctx, "Release "+in.Tag, err); e != nil {
				return e
			}
		} else {
			rel = r
		}
	} else if err := cl.Releases(ctx, pid, 2, func(r glapi.Release) (bool, error) {
		if r.UpcomingRelease || !def.AcceptsTag(r.TagName, false) {
			return false, nil
		}
		rel = &r
		return true, nil
	}); err != nil {
		if e := ps.fail(ctx, "Release", err); e != nil {
			return e
		}
	}
	if rel == nil && in.Tag == "" {
		out.Warnings = append(out.Warnings, "nessuna Release letta dal profilo in questo progetto")
	}
	if rel == nil {
		return nil
	}
	out.ReleaseTag = rel.TagName
	for _, l := range rel.Assets.Links {
		out.Assets = append(out.Assets, l.Name)
	}
	ro, res, _, err := s.readRelease(ctx, cl, def, svc, pid, *rel, it.Config.ReleaseEnvironment, it.Config.ArtifactJobs)
	if err != nil {
		return ps.fail(ctx, "Release "+rel.TagName, err)
	}
	fillPreviewRelease(out, ro, res)
	return nil
}

// fillPreviewRelease copia nell'anteprima la release letta, gli allegati, la distinta e le vulnerabilità.
func fillPreviewRelease(out *PreviewOutput, ro profile.ReleaseOutput, res resolved) {
	r := ro.Release
	out.Release = &r
	out.Warnings = append(out.Warnings, ro.Warnings...)
	for _, n := range res.FromLinks {
		out.AssetsRead = append(out.AssetsRead, "link: "+n)
	}
	for _, n := range res.FromJobs {
		out.AssetsRead = append(out.AssetsRead, "artefatto del job "+n)
	}
	for _, n := range res.Present {
		if !slices.Contains(out.Assets, n) {
			out.Assets = append(out.Assets, n)
		}
	}
	if ro.SBOM != nil {
		out.SBOM = &ghconn.PreviewSBOM{Format: ro.SBOM.Format, Components: profile.SBOMComponents(ro.SBOM.Document), Bytes: len(ro.SBOM.Document)}
	}
	if ro.Vulns != nil {
		pv := &ghconn.PreviewVulns{Scanner: ro.Vulns.Scanner, Total: len(ro.Vulns.Vulnerabilities), Summary: profile.Summarize(ro.Vulns.Vulnerabilities),
			Sample: ro.Vulns.Vulnerabilities}
		if len(pv.Sample) > 10 {
			pv.Sample = pv.Sample[:10]
		}
		if pv.Sample == nil {
			pv.Sample = []contract.Vulnerability{}
		}
		out.Vulns = pv
	}
}
