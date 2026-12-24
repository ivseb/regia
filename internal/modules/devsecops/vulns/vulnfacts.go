package vulns

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/internal/coresql"
)

// Fatti delle vulnerabilità per le condizioni dei processi: su un'applicazione contano le sue
// vulnerabilità, su una richiesta quelle delle applicazioni toccate dai suoi impatti. Per
// esempio un gate può dire «vuln_overdue: 0» prima di un rilascio, o una regola può aprire un
// rischio se «vuln_exceptions» supera una soglia.

// RegisterVuln registra nel motore il campo di ricerca della scadenza delle vulnerabilità e i
// fatti vuln_* di applicazioni e richieste, usati dalle condizioni di gate e di processo.
func (s *Service) RegisterVuln(eng *engine.Service) {
	// Nel linguaggio di query: le applicazioni con vulnerabilità da correggere
	// per data di scadenza, così «applicazioni con vulnerabilità scadute» è
	// «tipo: application scadenza_vulnerabilità: <oggi». Indici: findings_work_idx (scadenza) e
	// (tenant_id, application_element_id, status).
	eng.QueryField(engine.QueryField{
		Key: "vuln_due", Names: []string{"scadenza_vulnerabilità", "scadenza_vulnerabilita", "vulnerabilità", "vulnerabilita", "vulnerability_due"},
		Label: "Scadenza delle vulnerabilità da correggere (applicazioni): <oggi = scadute, -7g..+7g = in scadenza",
		Kind:  "date", Types: []string{architecture.AppType},
		Source: `select application_element_id as element_id, due_at as v from findings
			where stage in ` + OpenStages + ` and due_at is not null and application_element_id is not null`,
	})
	eng.Facts(architecture.AppType, s.vulnAppFacts, "vuln_overdue", "vuln_due_soon", "vuln_exceptions", "secrets_valid", "code_overdue")
	eng.Facts(architecture.RequestType, s.vulnRequestFacts)
	eng.DescribeFacts(architecture.AppType,
		engine.FactInfo{Key: "vuln_overdue", Name: "Problemi di sicurezza di ogni tipo oltre la scadenza", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "vuln_due_soon", Name: "Problemi di sicurezza di ogni tipo in scadenza (giorni del preavviso della politica)", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "vuln_exceptions", Name: "Eccezioni di sicurezza in vigore", Kind: "number", Example: "1"},
		engine.FactInfo{Key: "secrets_valid", Name: "Segreti nel codice che funzionano ancora", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "code_overdue", Name: "Problemi di codice, configurazione, licenze e segreti oltre la scadenza", Kind: "number", Example: "0"},
	)
	eng.DescribeFacts(architecture.RequestType,
		engine.FactInfo{Key: "vuln_overdue", Name: "Problemi di sicurezza di ogni tipo scaduti nelle applicazioni toccate dagli impatti", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "vuln_due_soon", Name: "Problemi di sicurezza di ogni tipo in scadenza nelle applicazioni toccate dagli impatti", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "vuln_exceptions", Name: "Eccezioni in vigore sulle applicazioni toccate dagli impatti", Kind: "number", Example: "1"},
		engine.FactInfo{Key: "secrets_valid", Name: "Segreti che funzionano ancora nel codice delle applicazioni toccate", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "code_overdue", Name: "Problemi di codice, configurazione, licenze e segreti scaduti nelle applicazioni toccate", Kind: "number", Example: "0"},
	)
}

// Testuale: i conteggi per gravità e le fasi aperte sono frammenti condivisi (countVulns, openStages).
var vulnFactsSQL = `
	select ` + CountVulns("f.due_at < $2") + `, ` + CountVulns("f.due_at >= $2 and f.due_at < $2 + $3::int * interval '1 day'") + `,
	       (select count(*) from vuln_exceptions x where x.application_id = any($1::uuid[]) and x.status = 'approved' and x.until >= $2::date),
	       count(*) filter (where f.validity = 'valid'), ` + CountVulns("f.category <> 'vulnerability' and f.due_at < $2") + `
	from findings f where f.application_element_id = any($1::uuid[]) and f.stage in ` + OpenStages + ` and (f.due_at is not null or f.validity = 'valid')`

func (s *Service) setVulnFacts(ctx context.Context, tx pgx.Tx, apps []string, f engine.Facts) error {
	if len(apps) == 0 {
		f.Set("vuln_overdue", 0)
		f.Set("vuln_due_soon", 0)
		f.Set("vuln_exceptions", 0)
		f.Set("secrets_valid", 0)
		f.Set("code_overdue", 0)
		return nil
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return err
	}
	var over, soon, exc, secrets, code int
	if err := tx.QueryRow(ctx, vulnFactsSQL, apps, s.NowUTC(), pol.SoonDays).Scan(&over, &soon, &exc, &secrets, &code); err != nil {
		return err
	}
	f.Set("vuln_overdue", over)
	f.Set("vuln_due_soon", soon)
	f.Set("vuln_exceptions", exc)
	f.Set("secrets_valid", secrets)
	f.Set("code_overdue", code)
	return nil
}

func (s *Service) vulnAppFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	return s.setVulnFacts(ctx, tx, []string{el.ID}, f)
}

func (s *Service) vulnRequestFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	apps, err := coresql.New(tx).RequestImpactApplications(ctx, el.ID)
	if err != nil {
		return err
	}
	return s.setVulnFacts(ctx, tx, apps, f)
}
