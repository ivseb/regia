package pipeline

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/checkmarx"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/xlsx"
)

// Importare i fogli dei risultati. Una persona porta i fogli Excel scaricati da Checkmarx; Regia mostra che cosa ci ha
// letto e dove lo metterebbe, e scrive solo dopo la conferma. Da lì i problemi seguono il percorso di tutti gli altri:
// scadenze, eccezioni, gate, avvisi e report.

const maxImportProjects = 500

// ResultCount sono i problemi di un tipo in un progetto del foglio.
type ResultCount struct {
	Kind     string `json:"kind"` // sca, containers, config, secrets, code
	Total    int    `json:"total"`
	Critical int    `json:"critical"`
	High     int    `json:"high"`
}

// ResultPart è un progetto del foglio con la parte dell'applicazione a cui corrisponde.
type ResultPart struct {
	Project   string        `json:"project"`
	Branch    string        `json:"branch"`
	ScannedAt time.Time     `json:"scanned_at"`
	Counts    []ResultCount `json:"counts"`
	// Service è il nome della parte: quella già in Regia, oppure quello proposto per crearla.
	Service       string `json:"service"`
	Known         bool   `json:"known"`
	ApplicationID string `json:"application_id"`
	Application   string `json:"application"`
	// Version: la versione che girava quando il foglio è stato fatto. Vuota se non c'è: i problemi si legano al ramo.
	Version string `json:"version"`
	// Latest: fra più rami dello stesso progetto è quello analizzato per ultimo. Se ne importa uno solo.
	Latest bool `json:"latest"`
}

// ResultsPreview è ciò che Regia ha letto nei fogli, prima di scrivere qualcosa.
type ResultsPreview struct {
	Parts    []ResultPart        `json:"parts"`
	Problems []checkmarx.Problem `json:"problems"`
	// CanCreate: chi importa può creare le parti che mancano.
	CanCreate bool `json:"can_create"`
}

// ResultsChoice è un progetto da importare. Application serve solo se la parte non ne ha già una.
type ResultsChoice struct {
	Project     string `json:"project"`
	Branch      string `json:"branch"`
	Service     string `json:"service"`
	Application string `json:"application"`
}

// ResultsImported è l'esito dell'importazione.
type ResultsImported struct {
	Parts    int `json:"parts"`
	Problems int `json:"problems"`
	// Unchanged: le analisi che c'erano già, o più vecchie di quelle ricevute.
	Unchanged int `json:"unchanged"`
}

// PreviewResults dice che cosa c'è nei fogli e dove andrebbe. Non scrive niente.
func (s *Service) PreviewResults(ctx context.Context, tx pgx.Tx, actor engine.Actor, sheets []xlsx.Sheet, loc *time.Location) (*ResultsPreview, error) {
	deliveries, problems, err := s.readResults(actor, sheets, loc)
	if err != nil {
		return nil, err
	}
	known, err := knownServices(ctx, tx, deliveries)
	if err != nil {
		return nil, err
	}
	latest := map[string]time.Time{}
	for _, d := range deliveries {
		if d.ScannedAt.After(latest[d.Project]) {
			latest[d.Project] = d.ScannedAt
		}
	}
	out := &ResultsPreview{Parts: make([]ResultPart, 0, len(deliveries)), Problems: problems, CanCreate: core.CanConfigure(actor)}
	taken := map[string]bool{}
	for _, d := range deliveries {
		p := ResultPart{Project: d.Project, Branch: d.Branch, ScannedAt: d.ScannedAt, Counts: countResults(d), Service: lastSegment(d.Project),
			Latest: d.ScannedAt.Equal(latest[d.Project]) && !taken[d.Project]}
		taken[d.Project] = taken[d.Project] || p.Latest
		if k, ok := known[d.Project]; ok {
			p.Service, p.Known, p.ApplicationID, p.Application = k.Name, true, k.ApplicationID, k.Application
			if p.Version, err = runningAt(ctx, tx, k.ID, d.ScannedAt); err != nil {
				return nil, err
			}
		}
		out.Parts = append(out.Parts, p)
	}
	return out, nil
}

// ImportResults scrive i progetti scelti. Ogni foglio è il quadro completo dei tipi che contiene per quel progetto: ciò
// che c'era in un'importazione precedente e non c'è più si chiude da solo.
func (s *Service) ImportResults(ctx context.Context, tx pgx.Tx, actor engine.Actor, sheets []xlsx.Sheet, choices []ResultsChoice, loc *time.Location) (*ResultsImported, error) {
	deliveries, _, err := s.readResults(actor, sheets, loc)
	if err != nil {
		return nil, err
	}
	if len(choices) == 0 {
		return nil, engine.Required("choices", "scegli almeno un progetto da importare")
	}
	out, used := &ResultsImported{}, map[string]string{}
	for _, c := range choices {
		at := slices.IndexFunc(deliveries, func(d *checkmarx.Delivery) bool { return d.Project == c.Project && d.Branch == c.Branch })
		if at < 0 {
			return nil, engine.InvalidParam("validation.devsecops.import_project", "choices", "project", c.Project, "nei fogli non c'è il progetto %s", c.Project)
		}
		name := core.Clip(strings.TrimSpace(c.Service), 200)
		if name == "" {
			return nil, engine.Required("service", "scrivi il nome della parte dell'applicazione")
		}
		if used[strings.ToLower(name)] != "" {
			return nil, engine.InvalidParam("validation.devsecops.import_same_part", "service", "service", name,
				"due righe finiscono nella parte %s: la seconda cancellerebbe la prima. Scegline una o cambia nome", name)
		}
		used[strings.ToLower(name)] = c.Project
		ref, err := s.importTarget(ctx, tx, actor, name, c)
		if err != nil {
			return nil, err
		}
		if err := s.importDelivery(ctx, tx, actor, ref, deliveries[at], out); err != nil {
			return nil, err
		}
		out.Parts++
	}
	return out, nil
}

func (s *Service) readResults(actor engine.Actor, sheets []xlsx.Sheet, loc *time.Location) ([]*checkmarx.Delivery, []checkmarx.Problem, error) {
	if !vulns.CanSecure(actor) {
		return nil, nil, engine.ErrForbidden
	}
	deliveries, problems := checkmarx.Sheets(sheets, loc, s.NowUTC())
	if len(deliveries) == 0 {
		return nil, nil, engine.InvalidCode("validation.devsecops.import_nothing", "file",
			"nei fogli non ci sono risultati di Checkmarx: servono almeno le colonne con il progetto, la gravità e il problema")
	}
	if len(deliveries) > maxImportProjects {
		return nil, nil, engine.InvalidParam("validation.devsecops.import_too_many", "file", "max", maxImportProjects, "troppi progetti in una volta (massimo %d)", maxImportProjects)
	}
	if problems == nil {
		problems = []checkmarx.Problem{}
	}
	return deliveries, problems, nil
}

// knownServices trova le parti che corrispondono ai progetti dei fogli. Quelle di applicazioni riservate che chi importa
// non vede si comportano come se non ci fossero: dirlo svelerebbe che esistono.
func knownServices(ctx context.Context, tx pgx.Tx, deliveries []*checkmarx.Delivery) (map[string]pipelinesql.ServicesOfProjectsRow, error) {
	projects := []string{}
	for _, d := range deliveries {
		if !slices.Contains(projects, d.Project) {
			projects = append(projects, d.Project)
		}
	}
	rows, err := pipelinesql.New(tx).ServicesOfProjects(ctx, projects)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	hidden, err := core.HiddenServices(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]pipelinesql.ServicesOfProjectsRow{}
	for _, r := range rows {
		if !hidden[r.ID] {
			out[r.Project] = r
		}
	}
	return out, nil
}

// importTarget è la parte in cui finisce un progetto: quella che c'è, con la sua applicazione, oppure una nuova.
func (s *Service) importTarget(ctx context.Context, tx pgx.Tx, actor engine.Actor, name string, c ResultsChoice) (contract.Service, error) {
	svc := contract.Service{Name: name}
	cur, err := pipelinesql.New(tx).ServiceForImport(ctx, name)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return svc, err
	}
	if err == nil {
		if err := core.ServiceReadable(ctx, tx, cur.ID); err != nil {
			return svc, err
		}
		if cur.ApplicationID != "" {
			// La parte resta dov'è: un'importazione non sposta il lavoro da un'applicazione a un'altra.
			if c.Application != "" && c.Application != cur.ApplicationID {
				return svc, engine.InvalidParam("validation.devsecops.import_other_app", "service", "service", name,
					"la parte %s è già di un'altra applicazione: usa un altro nome", name)
			}
			return svc, nil
		}
	}
	if !core.CanConfigure(actor) {
		return svc, engine.InvalidParam("validation.devsecops.import_cannot_create", "service", "service", name,
			"la parte %s non è di nessuna applicazione: la collega chi configura DevSecOps", name)
	}
	app, err := deploy.AppByRef(ctx, tx, c.Application)
	if err != nil {
		return svc, err
	}
	if app == "" {
		return svc, engine.Required("application", "scegli l'applicazione a cui appartengono le parti nuove")
	}
	if err := core.AppReadable(ctx, tx, app); err != nil {
		return svc, err
	}
	_, err = s.EnsureService(ctx, tx, actor, contract.Service{Name: name, Repository: c.Project, Application: app}, "manual", false)
	return svc, err
}

func (s *Service) importDelivery(ctx context.Context, tx pgx.Tx, actor engine.Actor, svc contract.Service, d *checkmarx.Delivery, out *ResultsImported) error {
	cur, err := pipelinesql.New(tx).ServiceForImport(ctx, svc.Name)
	if err != nil {
		return err
	}
	version, err := runningAt(ctx, tx, cur.ID, d.ScannedAt)
	if err != nil {
		return err
	}
	if version == "" {
		// Nessuna versione installata in quel momento: vale il nome del ramo, così l'importazione dopo sostituisce questa.
		if version = d.Branch; version == "" {
			version = "import"
		}
	}
	keep := func(rc *vulns.Receipt, err error) error {
		if err != nil {
			return err
		}
		if rc.Created {
			out.Problems += rc.Counts["total"]
		} else {
			out.Unchanged++
		}
		return nil
	}
	for _, r := range d.Reports() {
		in := contract.VulnReport{Service: svc, Version: version, Scanner: r.Scanner, ScannedAt: d.ScannedAt, Vulnerabilities: r.Vulnerabilities, Imported: true}
		if err := keep(s.ReceiveVulnReport(ctx, tx, actor, in)); err != nil {
			return err
		}
	}
	for _, c := range d.Scans() {
		in := contract.CodeScan{Service: svc, Version: version, Category: c.Category, Scanner: c.Scanner, ScannedAt: d.ScannedAt, Findings: c.Findings, Imported: true}
		if err := keep(s.PushCodeScan(ctx, tx, actor, in)); err != nil {
			return err
		}
	}
	return nil
}

// runningAt è la versione installata, o l'ultima pubblicata, nel momento dell'analisi. Attribuire il foglio a una
// versione uscita dopo direbbe che è stata analizzata, e non è vero.
func runningAt(ctx context.Context, tx pgx.Tx, serviceID string, at time.Time) (string, error) {
	return pipelinesql.New(tx).VersionRunningAt(ctx, pipelinesql.VersionRunningAtParams{ServiceID: serviceID, At: at})
}

func countResults(d *checkmarx.Delivery) []ResultCount {
	out := []ResultCount{}
	for _, k := range d.Kinds {
		c := ResultCount{Kind: k, Total: d.Count(k)}
		add := func(severity string) {
			switch strings.ToLower(severity) {
			case "critical":
				c.Critical++
			case "high":
				c.High++
			}
		}
		for _, v := range d.Vulnerabilities[k] {
			add(v.Severity)
		}
		for _, f := range d.Findings[k] {
			add(f.Severity)
		}
		out = append(out, c)
	}
	return out
}

func lastSegment(project string) string {
	return core.Clip(project[strings.LastIndex(project, "/")+1:], 200)
}
