package change

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/change/internal/changemgmtsql"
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
	devsecops.SetModelWindow(func(ctx context.Context, tx pgx.Tx, model string) (*devsecops.WindowSpec, error) {
		days, from, to, tz, ok, err := changemodel.Window(ctx, tx, model)
		if err != nil || !ok {
			return nil, err
		}
		return &devsecops.WindowSpec{Days: days, From: from, To: to, Timezone: tz}, nil
	})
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
	// changemodel.Check riceve i fatti come mappa per chiave: i nomi sono quelli scritti nelle condizioni.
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
// applicazione toccata), open_blocking_cves, open_valid_secrets, open_waivers, green_pipeline_controls, post_review.
// tipo_intervento è un campo del change e arriva con gli altri campi.
func (s *Service) conditionFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, set func(key string, vals ...any)) error {
	q := changemgmtsql.New(tx)
	apps, err := q.ConcernedApplicationFacts(ctx, changemgmtsql.ConcernedApplicationFactsParams{SourceID: el.ID, RelationKey: RelConcerns})
	if err != nil {
		return err
	}
	var crit []any
	var appIDs []string
	for _, a := range apps {
		appIDs = append(appIDs, a.ID)
		if a.Criticality != "" {
			crit = append(crit, a.Criticality)
		}
	}
	set("application.criticality", crit...)
	policy, err := q.ExposurePolicy(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	expField, expValues := policy.ExposureField, policy.ExposureValues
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
	blocking, err := q.BlockingCounts(ctx, appIDs)
	if err != nil {
		return err
	}
	set("open_blocking_cves", int(blocking.Cves))
	set("open_valid_secrets", int(blocking.ValidSecrets))
	set("open_waivers", int(blocking.Waivers))
	// Controlli della pipeline: l'ultimo esito di ogni servizio delle applicazioni è «passed» (ce n'è almeno uno).
	checks, err := q.PipelineChecks(ctx, appIDs)
	if err != nil {
		return err
	}
	set("green_pipeline_controls", checks.Total > 0 && checks.Total == checks.Green)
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
		engine.FactInfo{Key: "open_blocking_cves", Name: "Problemi di sicurezza gravi, di ogni tipo, ancora aperti nelle applicazioni toccate", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "open_valid_secrets", Name: "Segreti che funzionano ancora nel codice delle applicazioni toccate", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "open_waivers", Name: "Deroghe alle vulnerabilità ancora aperte", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "green_pipeline_controls", Name: "Gli ultimi controlli della pipeline sono tutti passati", Kind: "bool", Values: yn},
		engine.FactInfo{Key: "post_review", Name: "Esito della revisione a posteriori del CAB", Kind: "text", Values: []string{"da fare", "confermata", "negativa"}},
	)
}
