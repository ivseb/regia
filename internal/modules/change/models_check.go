package change

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
)

// Collegamento ai modelli di change standard. Un modello vale per un change se è approvato,
// non scaduto, senza revoca proposta, se la sua condizione è vera sui fatti del change e della sua
// applicazione e se la finestra del change sta in quella del modello (changemodel.Check).

// FieldIntervention è il tipo di intervento del change (campo del pacchetto dei campi): le condizioni dei
// modelli lo leggono con lo stesso nome.
const FieldIntervention = "tipo_intervento"

// ConnectModels imposta ModelCheck su questo servizio: da qui il fatto standard_model_valid e il passaggio
// «Autorizza con il modello standard» consultano il catalogo dei modelli. Va chiamato una volta, all'avvio.
func (s *Service) ConnectModels() {
	ModelCheck = s.checkModel
	// La finestra del modello vale per il cancello di rilascio dei change standard senza finestra propria.
	devsecops.ModelWindow = func(ctx context.Context, tx pgx.Tx, model string) (*devsecops.WindowSpec, error) {
		days, from, to, tz, ok, err := changemodel.Window(ctx, tx, model)
		if err != nil || !ok {
			return nil, err
		}
		return &devsecops.WindowSpec{Days: days, From: from, To: to, Timezone: tz}, nil
	}
}

// skipModelKey: chi calcola i fatti per un controllo del modello non deve richiamare il controllo.
type skipModelKey struct{}

// checkModel: il change segue il modello indicato nel campo modello_standard?
func (s *Service) checkModel(ctx context.Context, tx pgx.Tx, el *engine.Element) (bool, string, error) {
	model, _ := el.Fields[FieldModel].(string)
	model = strings.TrimSpace(model)
	if model == "" {
		return false, "il change non indica un modello standard", nil
	}
	// I fatti del change come li vedono le condizioni (i campi a scelta col loro nome), senza rientrare qui.
	f, err := s.eng.ElementFacts(context.WithValue(ctx, skipModelKey{}, true), tx, el)
	if err != nil {
		return false, "", err
	}
	facts := make(map[string]any, len(f))
	for k, v := range f {
		facts[k] = v
	}
	ok, why, err := changemodel.Check(ctx, tx, model, facts, windowStart(el))
	return ok, why, err
}

// windowStart è l'inizio della finestra del change (zero se non c'è).
func windowStart(el *engine.Element) time.Time {
	switch v := el.Fields[FieldWindowStart].(type) {
	case time.Time:
		return v
	case string:
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04"} {
			if t, err := time.Parse(layout, v); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

// condFacts: i fatti per le condizioni dei modelli, sul fatto del change (registrati accanto agli altri).
func (s *Service) condFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	if err := s.conditionFacts(ctx, tx, el, func(key string, vals ...any) { f.Set(key, vals...) }); err != nil {
		return err
	}
	return nil
}

// conditionFacts calcola i fatti dei modelli: applicazione.criticita e applicazione.esposizione (una voce per
// applicazione toccata), open_blocking_cves, open_waivers, green_pipeline_controls, post_review.
// tipo_intervento è un campo del change e arriva con gli altri campi.
func (s *Service) conditionFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, set func(key string, vals ...any)) error {
	rows, err := tx.Query(ctx, `select r.target_id::text, coalesce(a.criticality, '') from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = $2
		join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null
		left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		where r.source_id::text = $1 order by 1`, el.ID, RelConcerns)
	if err != nil {
		return err
	}
	var crit []any
	var appIDs []string
	for rows.Next() {
		var id, c string
		if err := rows.Scan(&id, &c); err != nil {
			rows.Close()
			return err
		}
		appIDs = append(appIDs, id)
		if c != "" {
			crit = append(crit, c)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	set("application.criticality", crit...)
	var expField *string
	var expValues []string
	if err := tx.QueryRow(ctx, `select exposure_field, exposure_values from vuln_policy`).Scan(&expField, &expValues); err != nil && err != pgx.ErrNoRows {
		return err
	}
	var expo []any
	for _, id := range appIDs {
		v := "internal"
		if expField != nil && *expField != "" {
			app, err := s.eng.Get(ctx, tx, engine.SystemReader, id)
			if err != nil {
				return err
			}
			if got := strings.TrimSpace(fmt.Sprint(app.Fields[*expField])); got != "" {
				for _, x := range expValues {
					if strings.EqualFold(x, got) {
						v = "exposed"
					}
				}
			}
		}
		expo = append(expo, v)
	}
	set("application.exposure", expo...)
	var cves, waivers int
	if err := tx.QueryRow(ctx, `select
		(select count(*) from findings where application_element_id::text = any($1) and status = 'open' and severity in ('critical', 'high')),
		(select count(*) from vuln_exceptions where application_id::text = any($1) and status in ('pending', 'approved'))`, appIDs).Scan(&cves, &waivers); err != nil {
		return err
	}
	set("open_blocking_cves", cves)
	set("open_waivers", waivers)
	// Controlli della pipeline: l'ultimo esito di ogni servizio delle applicazioni è «passed» (ce n'è almeno uno).
	var tot, green int
	if err := tx.QueryRow(ctx, `select count(*), count(*) filter (where verdict = 'passed') from (
			select distinct on (sv.id) c.verdict from services sv join check_runs c on c.tenant_id = sv.tenant_id and c.service_id = sv.id
			where sv.application_element_id::text = any($1) order by sv.id, c.at desc) x`, appIDs).Scan(&tot, &green); err != nil {
		return err
	}
	set("green_pipeline_controls", tot > 0 && tot == green)
	st, err := governance.PostReviewState(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	if st != "" {
		set("post_review", st)
	}
	return nil
}

func describeModelFacts(eng *engine.Service) {
	yn := []string{"sì", "no"}
	eng.DescribeFacts(TypeKey,
		engine.FactInfo{Key: "application.criticality", Name: "Criticità delle applicazioni toccate", Kind: "text", Values: []string{"low", "medium", "high", "critical"}, ValueNames: engine.CriticalityValueNames},
		engine.FactInfo{Key: "application.exposure", Name: "Esposizione delle applicazioni toccate", Kind: "text", Values: []string{"exposed", "internal"}, ValueNames: map[string]string{"exposed": "esposte", "internal": "interne"}},
		engine.FactInfo{Key: "open_blocking_cves", Name: "Vulnerabilità gravi ancora aperte nelle applicazioni toccate", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "open_waivers", Name: "Deroghe alle vulnerabilità ancora aperte", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "green_pipeline_controls", Name: "Gli ultimi controlli della pipeline sono tutti passati", Kind: "bool", Values: yn},
		engine.FactInfo{Key: "post_review", Name: "Esito della revisione a posteriori del CAB", Kind: "text", Values: []string{"da fare", "confermata", "negativa"}},
	)
}
