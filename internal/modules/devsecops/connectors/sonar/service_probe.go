package sonar

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/sonar/sonarapi"
	"regia/internal/platform/db"
)

// TestResult è l'esito della prova di connessione.
type TestResult struct {
	OK       bool          `json:"ok"`
	Message  string        `json:"message"`
	Version  string        `json:"version,omitempty"`
	Visible  int           `json:"visible"` // progetti visibili al token
	Details  []string      `json:"details"`
	Warnings []string      `json:"warnings"`
	Projects []ProjectTest `json:"projects"`
}

// ProjectTest è l'esito della lettura di un progetto.
type ProjectTest struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Readable bool   `json:"readable"`
	Gate     string `json:"gate,omitempty"` // ok | warn | error | none
	Error    string `json:"error,omitempty"`
}

// MaxTestProjects è il numero massimo di progetti letti dalla prova.
const MaxTestProjects = 10

// Test prova la connessione con la configurazione salvata: il token, l'elenco dei progetti
// visibili (con l'organizzazione su Cloud), poi il quality gate di alcuni progetti (quelli
// indicati per chiave, o i primi visibili).
func (s *Service) Test(ctx context.Context, a Actor, id string) (*TestResult, error) {
	var it *Integration
	var sec secrets
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, sec, err = s.load(ctx, tx, id)
		return err
	}); err != nil {
		return nil, err
	}
	res := &TestResult{Details: []string{}, Warnings: []string{}, Projects: []ProjectTest{}}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cl, err := s.client(it.Config, sec)
	if err != nil {
		res.Message = "Connessione non riuscita: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	if err := cl.Validate(ctx); err != nil {
		res.Message = "Connessione non riuscita: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	via := ""
	if it.Config.UseProxy {
		via = " tramite il proxy " + s.Proxy()
	}
	if cl.Basic() {
		res.Details = append(res.Details, "Il server accetta il token solo come utente di Basic, il modo di SonarQube 9.x: funziona, ma dalla 10.0 si usa «Authorization: Bearer».")
	}
	if !it.Config.Cloud {
		res.Version = cl.Version(ctx)
	}
	list, total, err := cl.Projects(ctx, MaxProjects)
	if err != nil {
		res.Message = "Token accettato, ma l'elenco dei progetti non si legge: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	res.Visible = total
	sample := testSample(it.Config, list)
	if total == 0 {
		res.Warnings = append(res.Warnings, "Il token non vede nessun progetto: dai all'utente il permesso «Browse» sui progetti da leggere.")
	}
	allOK, fatal := probeProjects(ctx, cl, it.Config, sample, res)
	if fatal {
		return s.recordTest(ctx, a, id, res)
	}
	addTestDetails(res, it.Config)
	where := it.Config.BaseURL
	if it.Config.Organization != "" {
		where += " (organizzazione " + it.Config.Organization + ")"
	}
	if !allOK {
		res.Message = fmt.Sprintf("Accesso riuscito a %s%s, ma alcuni progetti non si leggono.", where, via)
		return s.recordTest(ctx, a, id, res)
	}
	res.OK = true
	res.Message = fmt.Sprintf("Connessione riuscita con %s%s. Progetti visibili al token: %d.", where, via, total)
	return s.recordTest(ctx, a, id, res)
}

// testSample sceglie i progetti da provare: quelli configurati o i primi visibili al token.
func testSample(cfg Config, list []sonarapi.Project) []sonarapi.Project {
	names := map[string]string{}
	for _, p := range list {
		names[p.Key] = p.Name
	}
	var sample []sonarapi.Project
	if len(cfg.ProjectKeys) > 0 {
		for _, k := range cfg.ProjectKeys {
			if len(sample) >= MaxTestProjects {
				break
			}
			n := names[k]
			if n == "" {
				n = k
			}
			sample = append(sample, sonarapi.Project{Key: k, Name: n})
		}
	} else {
		sample = list[:min(len(list), MaxTestProjects)]
	}
	return sample
}

// probeProjects legge il quality gate di ogni progetto di prova e ne aggiunge l'esito a res;
// fatal è vero se la connessione è caduta e la prova va chiusa subito.
func probeProjects(ctx context.Context, cl *sonarapi.Client, cfg Config, sample []sonarapi.Project, res *TestResult) (allOK, fatal bool) {
	allOK = true
	for _, p := range sample {
		pt := ProjectTest{Key: p.Key, Name: p.Name}
		g, err := cl.QualityGate(ctx, p.Key, cfg.Branch)
		if err != nil {
			pt.Error = err.Error()
			allOK = false
			res.Projects = append(res.Projects, pt)
			if sonarapi.StatusOf(err) == 0 {
				res.Message = "Connessione non riuscita: " + err.Error()
				return allOK, true
			}
			continue
		}
		pt.Readable, pt.Gate = true, strings.ToLower(g.Status)
		if pt.Gate == "none" {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: nessun quality gate calcolato (progetto mai analizzato, o senza gate assegnato).", p.Key))
		}
		res.Projects = append(res.Projects, pt)
	}
	return allOK, false
}

// addTestDetails aggiunge le note finali sulla sola lettura e sul ramo letto.
func addTestDetails(res *TestResult, cfg Config) {
	res.Details = append(res.Details,
		"Regia legge soltanto (solo richieste GET) e non può verificare che il token non abbia altri permessi: usa un utente tecnico con il solo «Browse» sui progetti.",
		"Si leggono soltanto i progetti associati a un'applicazione: quality gate con le condizioni, metriche principali e data dell'ultima analisi.")
	if cfg.Branch != "" {
		res.Details = append(res.Details, "Si legge il ramo «"+cfg.Branch+"» di ogni progetto, invece del principale.")
	}
}

func (s *Service) recordTest(ctx context.Context, a Actor, id string, r *TestResult) (*TestResult, error) {
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.sonar.test", "integration", id, struct {
			OK      bool `json:"ok"`
			Visible int  `json:"visible"`
		}{r.OK, r.Visible})
	})
	return r, err
}
