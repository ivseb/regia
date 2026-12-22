package alm

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/platform/db"
)

// TestResult è l'esito della prova di connessione.
type TestResult struct {
	OK       bool          `json:"ok"`
	Message  string        `json:"message"`
	Method   string        `json:"method,omitempty"` // metodo di accesso riuscito
	Details  []string      `json:"details"`
	Warnings []string      `json:"warnings"`
	Projects []ProjectTest `json:"projects"`
}

// ProjectTest è l'esito della lettura di un progetto.
type ProjectTest struct {
	Project     string           `json:"project"` // dominio/progetto
	Readable    bool             `json:"readable"`
	Collections []CollectionTest `json:"collections"`
	Error       string           `json:"error,omitempty"`
}

// CollectionTest è l'esito della lettura di una collezione.
type CollectionTest struct {
	Collection string `json:"collection"`
	Label      string `json:"label"`
	Readable   bool   `json:"readable"`
	Sample     int    `json:"sample"` // entità viste (al massimo 5)
	Error      string `json:"error,omitempty"`
}

// Test prova la connessione con la configurazione salvata: accesso e sessione, poi, per ogni
// progetto, la lettura di test set (con il campo del numero di change), istanze, esecuzioni e
// difetti. Alla fine chiude la sessione, che occupa una licenza.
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
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cl, err := s.client(it.Config, sec)
	if err != nil {
		res.Message = "Connessione non riuscita: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	defer cl.Logout(ctx)
	if err := cl.Login(ctx); err != nil {
		res.Message = "Connessione non riuscita: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	res.Method = cl.Method()
	who := s.describeIdentity(it.Config)
	addLoginMethodDetail(res)
	visible := visibleProjects(ctx, cl)
	changeLabel := ""
	allOK := true
	for _, p := range it.Config.Projects {
		readable, fatal := probeProject(ctx, cl, it.Config, p, visible, res, &changeLabel)
		if fatal {
			return s.recordTest(ctx, a, id, res)
		}
		if !readable {
			allOK = false
		}
	}
	addTestDetails(res, it.Config, changeLabel)
	if !allOK {
		res.Message = fmt.Sprintf("Accesso riuscito a %s %s, ma alcuni progetti non si leggono.", it.Config.BaseURL, who)
		return s.recordTest(ctx, a, id, res)
	}
	res.OK = true
	res.Message = fmt.Sprintf("Connessione riuscita con %s %s. Progetti leggibili: %d.", it.Config.BaseURL, who, len(res.Projects))
	return s.recordTest(ctx, a, id, res)
}

// describeIdentity dice con quale utente o API key, e con quale proxy, si è entrati.
func (s *Service) describeIdentity(c Config) string {
	who := fmt.Sprintf("con l'utente di servizio «%s»", c.Username)
	if c.Auth == string(almapi.AuthAPIKey) {
		who = fmt.Sprintf("con l'API key «%s»", c.ClientID)
	}
	if c.UseProxy {
		who += " tramite il proxy " + s.Proxy()
	}
	return who
}

// addLoginMethodDetail spiega quale metodo di accesso ha funzionato.
func addLoginMethodDetail(res *TestResult) {
	switch res.Method {
	case almapi.MethodOAuth2Login:
		res.Details = append(res.Details, "Accesso con rest/oauth2/login: è il metodo delle versioni da 12.60 a 14.x. Funziona, ma OpenText lo indica come superato dalle versioni 15.00 in poi.")
	case almapi.MethodALMAuthenticate:
		res.Details = append(res.Details, "Accesso con authentication-point/alm-authenticate, il metodo consigliato da OpenText.")
	}
}

// visibleProjects elenca i progetti che l'utente vede; vuoto se l'elenco non si legge.
func visibleProjects(ctx context.Context, cl *almapi.Client) map[string]bool {
	visible := map[string]bool{}
	if doms, err := cl.Projects(ctx); err == nil {
		for _, d := range doms {
			for _, p := range d.Projects {
				visible[strings.ToLower(d.Name+"/"+p)] = true
			}
		}
	}
	return visible
}

// probeColl è una collezione di ALM da leggere nella prova, con i campi richiesti.
type probeColl struct {
	coll, label string
	fields      []string
}

// probeCollections elenca le collezioni da provare in un progetto secondo la configurazione.
func probeCollections(cfg Config) []probeColl {
	setFields := []string{"id", "name"}
	if cfg.ChangeSource == ChangeTestSetField {
		setFields = append(setFields, cfg.ChangeField)
	}
	if cfg.AppSource == AppTestSetField {
		setFields = append(setFields, cfg.AppField)
	}
	colls := []probeColl{
		{"test-sets", "Test set", setFields},
		{"test-instances", "Istanze di test", []string{"id", "status"}},
		{"runs", "Esecuzioni", []string{"id", "status"}},
		{"defects", "Difetti", []string{"id", "status", "severity"}},
	}
	switch cfg.ChangeSource {
	case ChangeCycleField:
		colls = append(colls, probeColl{"release-cycles", "Cicli", []string{"id", "name", cfg.ChangeField}})
	case ChangeReleaseField:
		colls = append(colls, probeColl{"releases", "Release", []string{"id", "name", cfg.ChangeField}})
	}
	return colls
}

// probeProject prova un progetto e ne aggiunge l'esito a res.Projects; fatal è vero se la
// connessione è caduta e la prova va chiusa subito.
func probeProject(ctx context.Context, cl *almapi.Client, cfg Config, p Project, visible map[string]bool, res *TestResult, changeLabel *string) (readable, fatal bool) {
	pt := ProjectTest{Project: p.key(), Collections: []CollectionTest{}}
	if len(visible) > 0 && !visible[strings.ToLower(p.key())] {
		pt.Error = "il progetto non è tra quelli visibili all'utente: controlla dominio e progetto, o assegna l'utente al progetto"
		res.Projects = append(res.Projects, pt)
		return false, false
	}
	pt.Readable = true
	for _, c := range probeCollections(cfg) {
		ct, err := probeCollection(ctx, cl, cfg, p, c, res, changeLabel)
		pt.Collections = append(pt.Collections, ct)
		if err != nil {
			pt.Readable = false
			if almapi.StatusOf(err) == 0 {
				res.Message = "Connessione non riuscita: " + err.Error()
				res.Projects = append(res.Projects, pt)
				return false, true
			}
		}
	}
	res.Projects = append(res.Projects, pt)
	return pt.Readable, false
}

// probeCollection legge al massimo cinque entità di una collezione e aggiunge a res gli avvisi.
func probeCollection(ctx context.Context, cl *almapi.Client, cfg Config, p Project, c probeColl, res *TestResult, changeLabel *string) (CollectionTest, error) {
	ct := CollectionTest{Collection: c.coll, Label: c.label}
	withChange := 0
	err := cl.Entities(ctx, almapi.Query{Domain: p.Domain, Project: p.Project, Collection: c.coll, Fields: c.fields,
		OrderBy: "last-modified[DESC]", Limit: 5}, func(e almapi.Entity) (bool, error) {
		ct.Sample++
		if cfg.ChangeField != "" && e[cfg.ChangeField] != "" {
			withChange++
		}
		return false, nil
	})
	if err != nil {
		ct.Error = err.Error()
		return ct, err
	}
	ct.Readable = true
	if ct.Sample == 0 && c.coll != "defects" {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s: «%s» risponde ma è vuota.", p.key(), c.coll))
	}
	isChangeColl := (c.coll == "test-sets" && cfg.ChangeSource == ChangeTestSetField) ||
		(c.coll == "release-cycles" && cfg.ChangeSource == ChangeCycleField) || (c.coll == "releases" && cfg.ChangeSource == ChangeReleaseField)
	if isChangeColl && ct.Sample > 0 {
		*changeLabel = c.label
		if withChange == 0 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: il campo %s esiste ma è vuoto negli ultimi %d %s modificati. Controlla che sia il campo giusto.",
				p.key(), cfg.ChangeField, ct.Sample, strings.ToLower(c.label)))
		}
	}
	return ct, nil
}

// addTestDetails aggiunge le note finali: sola lettura, licenza e dove si legge il change.
func addTestDetails(res *TestResult, cfg Config, changeLabel string) {
	res.Details = append(res.Details,
		"Regia legge soltanto e non può verificare che l'utente non abbia permessi di scrittura: dagli in ALM un gruppo di sola lettura (Viewer) sui progetti.",
		"Ogni lettura apre una sessione REST, che occupa una licenza di ALM per qualche secondo, e la chiude alla fine.")
	switch cfg.ChangeSource {
	case ChangeTestSetName:
		res.Details = append(res.Details, "Il numero di change si cerca nel nome del test set con l'espressione «"+cfg.ChangePattern+"».")
	default:
		if changeLabel != "" {
			res.Details = append(res.Details, fmt.Sprintf("Il numero di change si legge dal campo %s (%s).", cfg.ChangeField, strings.ToLower(changeLabel)))
		}
	}
}

func (s *Service) recordTest(ctx context.Context, a Actor, id string, r *TestResult) (*TestResult, error) {
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.alm.test", "integration", id, testAudit{OK: r.OK, Method: r.Method})
	})
	return r, err
}
