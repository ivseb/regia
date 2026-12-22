package gate

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/core"
)

// Regola del gate «code_quality» (Qualità del codice): il quality gate di Sonar dei progetti
// associati all'applicazione del rilascio, dall'ultima lettura del connettore Sonar in sola
// lettura (sonarfacts.go). La regola guarda il ramo letto dall'integrazione (di solito il
// principale), non la versione esatta del rilascio: la soglia sull'età dell'analisi evita di
// passare con un'analisi vecchia.

// qualityParams sono i parametri della regola.
type qualityParams struct {
	RequireAnalysis bool `json:"require_analysis"` // senza progetti Sonar letti il gate fallisce
	MaxAgeDays      int  `json:"max_age_days"`     // analisi al massimo di N giorni fa; 0 = non conta
}

func (s *Service) ruleQuality(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error) {
	var p qualityParams
	if err := StrictDecode(r.Params, &p); err != nil {
		return nil, err
	}
	link := s.elementLinkOf("application", g.app.Key, "production")
	list, err := core.AppQuality(ctx, tx, g.AppID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		if p.RequireAnalysis {
			return []GateReason{g.Reason(r, "fail", "Nessun progetto Sonar letto per l'applicazione: associa i progetti in Configurazione → Integrazioni → Sonar.", link)}, nil
		}
		return []GateReason{g.Reason(r, "pass", "Nessun progetto Sonar associato all'applicazione: la regola non si applica.", link)}, nil
	}
	var problems []string
	firstBad := ""
	passed := 0
	for _, q := range list {
		var why []string
		switch q.Gate {
		case "error":
			var failing []string
			for _, c := range q.Conditions {
				if strings.EqualFold(c.Status, "ERROR") {
					failing = append(failing, c.Text())
				}
			}
			msg := "quality gate non superato"
			if len(failing) > 0 {
				msg += " (" + strings.Join(failing, "; ") + ")"
			}
			why = append(why, msg)
		case "none":
			why = append(why, "nessun quality gate calcolato")
		}
		if p.MaxAgeDays > 0 {
			if q.Analysis == nil {
				why = append(why, "nessuna analisi")
			} else if days := int(g.now.Sub(*q.Analysis).Hours() / 24); days > p.MaxAgeDays {
				why = append(why, fmt.Sprintf("ultima analisi di %d giorni fa (al massimo %d)", days, p.MaxAgeDays))
			}
		}
		if len(why) == 0 {
			passed++
			continue
		}
		if firstBad == "" {
			firstBad = q.URL
		}
		problems = append(problems, fmt.Sprintf("«%s»: %s", q.Name, strings.Join(why, ", ")))
	}
	if len(problems) > 0 {
		if firstBad != "" {
			link = firstBad
		}
		return []GateReason{g.Reason(r, "fail", fmt.Sprintf("Sonar, %d progetti su %d a posto. Non va: %s.", passed, len(list), strings.Join(problems, "; ")), link)}, nil
	}
	if len(list) == 1 {
		return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Quality gate Sonar superato per «%s».", list[0].Name), list[0].URL)}, nil
	}
	return []GateReason{g.Reason(r, "pass", fmt.Sprintf("Quality gate Sonar superato per tutti i %d progetti dell'applicazione.", len(list)), link)}, nil
}
