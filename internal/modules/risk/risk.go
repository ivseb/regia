// Package risk è la parte di GRC dei rischi, delle terze parti e degli incidenti:
//   - rischi ICT (elemento "risk") valutati su una matrice configurabile probabilità ×
//     impatto, con rischio inerente e residuo, trattamento con piano e scadenza, accettazione
//     approvata dal motore delle approvazioni (politica "@risk_acceptance");
//   - fornitori ICT (elemento "ict_provider") con i contratti, le applicazioni servite e il
//     fatto calcolato "critico"; registro delle informazioni esportabile in CSV con colonne
//     configurabili; scadenze contrattuali con preavviso;
//   - incidenti (elemento "incident") con timeline, applicazioni impattate, classificazione
//     normativa per schemi del tenant (criteri e regola nel linguaggio di condizioni), notifiche
//     normative con le scadenze di ogni tappa, postmortem con azioni correttive (task).
//
// Come negli altri moduli nessun contenuto è nel codice: matrici, livelli, soglie, schemi,
// criteri, scadenze e politica arrivano dal pacchetto di partenza (starter/) e si
// modificano per tenant. I testi delle norme non ci sono: solo riferimenti e riassunti.
package risk

import (
	"time"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/overview"
	"regia/internal/modules/risk/providers"
	"regia/internal/modules/risk/risks"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
)

// Register collega il modulo al motore: fatti, azioni delle regole, pacchetti di partenza dei
// processi ed esito dell'approvazione dell'accettazione del rischio.
func Register(eng *engine.Service, ap *approval.Service) *Service {
	overview.RegisterDeadlines()
	s := newService()
	*s.coreService = core.Service{Eng: eng, Ap: ap, Now: time.Now}
	eng.Facts(core.RiskType, s.RiskFacts)
	eng.FixedPhases(core.RiskType, "In trattamento")
	eng.Facts(core.IncidentType, s.IncidentFacts)
	eng.OnTransitionWarning(s.CancelNotice)
	eng.Facts(core.ProviderType, s.ProviderFacts)
	eng.Facts(core.AppType, s.AppFacts, "ict_suppliers", "risks_over_threshold")
	eng.FactModule(core.AppType, modules.GRC, "ict_suppliers", "risks_over_threshold")
	eng.Action(core.ActionAcceptance, s.ActionAcceptance, core.CheckIn(core.AcceptanceRefs, "stadio dell'accettazione"))
	eng.Action(core.ActionIncident, s.ActionIncident, core.CheckIn(core.IncidentRefs, "stadio dell'incidente"))
	if ap != nil {
		ap.OnClose(core.SubjectAcceptance, s.CloseAcceptance)
		ap.SeparateRequester(core.SubjectAcceptance)
	}
	describe(eng)
	for _, f := range processFiles {
		raw, err := starters.ReadFile("starter/" + f)
		if err != nil {
			panic(err)
		}
		eng.Starter(raw)
	}
	return s
}

func describe(eng *engine.Service) {
	treat := []string{"mitigate", "accept", "transfer", "avoid"}
	eng.InputFacts(core.RiskType, "treatment", "treatment_plan", "treatment_due", "review", "category")
	eng.InputFacts(core.IncidentType, "affected_customers", "affected_customers_pct", "downtime_minutes", "data_loss", "financial_impact", "member_states", "reputational_impact")
	eng.DescribeFacts(core.RiskType,
		engine.FactInfo{Key: "inherent_score", Name: "Punteggio del rischio inerente", Kind: "number", Example: "12"},
		engine.FactInfo{Key: "inherent_level", Name: "Livello del rischio inerente", Kind: "text", Example: "high"},
		engine.FactInfo{Key: "residual_score", Name: "Punteggio del rischio residuo", Kind: "number", Example: "6"},
		engine.FactInfo{Key: "residual_level", Name: "Livello del rischio residuo", Kind: "text", Example: "medium"},
		engine.FactInfo{Key: "over_threshold", Name: "Residuo oltre la soglia di attenzione", Kind: "bool", Values: []string{"sì", "no"}},
		engine.FactInfo{Key: "treatment", Name: "Trattamento", Kind: "text", Values: treat, ValueNames: risks.Treatments},
		engine.FactInfo{Key: "treatment_plan", Name: "Piano di trattamento", Kind: "presence"},
		engine.FactInfo{Key: "treatment_due", Name: "Scadenza del trattamento", Kind: "date", Example: "2027-03-31"},
		engine.FactInfo{Key: "review", Name: "Prossima revisione", Kind: "date", Example: "2027-06-30"},
		engine.FactInfo{Key: "category", Name: "Categoria del rischio", Kind: "text", Example: "Terze parti"},
		engine.FactInfo{Key: "acceptance", Name: "Stato dell'accettazione", Kind: "text", Values: []string{"none", "pending", "accepted", "rejected", "expired"}, ValueNames: risks.AcceptanceNames},
		engine.FactInfo{Key: "controls", Name: "Controlli che lo mitigano", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "applications", Name: "Applicazioni esposte", Kind: "text"},
		engine.FactInfo{Key: "suppliers", Name: "Fornitori esposti", Kind: "text"},
		engine.FactInfo{Key: "critical_function", Name: "Riguarda una funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "incidents", Name: "Incidenti che lo hanno concretizzato", Kind: "number", Example: "0"},
	)
	engine.ProtectType(core.RiskType, rbac.RiskRead)
	engine.ProtectType(core.IncidentType, rbac.IncidentRead)
	engine.ProtectType(core.ProviderType, rbac.ProviderRead)
	eng.DescribeFacts(core.IncidentType,
		engine.FactInfo{Key: "affected_customers", Name: "Clienti coinvolti", Kind: "number", Example: "12000"},
		engine.FactInfo{Key: "affected_customers_pct", Name: "Clienti coinvolti (%)", Kind: "number", Example: "8"},
		engine.FactInfo{Key: "duration_hours", Name: "Durata dalla rilevazione (ore)", Kind: "number", Example: "6"},
		engine.FactInfo{Key: "downtime_minutes", Name: "Fermo del servizio (minuti)", Kind: "number", Example: "90"},
		engine.FactInfo{Key: "data_loss", Name: "Perdita di dati", Kind: "text", Values: []string{"availability", "integrity", "confidentiality", "authenticity"}, ValueNames: incidents.DataLoss},
		engine.FactInfo{Key: "financial_impact", Name: "Impatto economico (euro)", Kind: "number", Example: "150000"},
		engine.FactInfo{Key: "member_states", Name: "Stati membri coinvolti", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "reputational_impact", Name: "Impatto reputazionale", Kind: "bool"},
		engine.FactInfo{Key: "critical_function", Name: "Colpisce una funzione critica (DORA)", Kind: "bool"},
		engine.FactInfo{Key: "max_criticality", Name: "Criticità massima delle applicazioni impattate", Kind: "text", Values: []string{"low", "medium", "high", "critical"}, ValueNames: engine.CriticalityValueNames, Aliases: engine.CriticalityAliases},
		engine.FactInfo{Key: "applications", Name: "Applicazioni impattate", Kind: "text"},
		engine.FactInfo{Key: "cause", Name: "Causa", Kind: "text", Values: incidents.CauseCodes(), ValueNames: incidents.Causes},
		engine.FactInfo{Key: "recurring", Name: "Incidente ricorrente", Kind: "bool"},
		engine.FactInfo{Key: "major", Name: "Classificato grave o significativo da uno schema", Kind: "bool"},
		engine.FactInfo{Key: "classification", Name: "Schemi con esito positivo", Kind: "text", Example: "dora"},
		engine.FactInfo{Key: "open_notifications", Name: "Notifiche normative non ancora inviate", Kind: "number", Example: "0"},
		engine.FactInfo{Key: "postmortem", Name: "Postmortem compilato", Kind: "presence"},
		engine.FactInfo{Key: "corrective_actions", Name: "Azioni correttive", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "open_actions", Name: "Azioni correttive aperte", Kind: "number", Example: "1"},
	)
	eng.DescribeFacts(core.ProviderType,
		engine.FactInfo{Key: "critical", Name: "Fornitore critico (calcolato)", Kind: "bool"},
		engine.FactInfo{Key: "critical_functions", Name: "Applicazioni con funzione critica servite", Kind: "number", Example: "1"},
		engine.FactInfo{Key: "applications", Name: "Applicazioni servite", Kind: "text"},
		engine.FactInfo{Key: "country", Name: "Paese della sede", Kind: "text", Example: "IT"},
		engine.FactInfo{Key: "intragroup", Name: "Fornitore intragruppo", Kind: "bool"},
		engine.FactInfo{Key: "substitutability", Name: "Sostituibilità", Kind: "text", Values: []string{"easy", "medium", "hard", "none"}, ValueNames: providers.Substitutability},
		engine.FactInfo{Key: "contracts", Name: "Contratti", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "contract_end", Name: "Prima scadenza contrattuale", Kind: "date", Example: "2027-01-31"},
	)
	eng.DescribeFacts(core.AppType,
		engine.FactInfo{Key: "ict_suppliers", Name: "Fornitori ICT da cui dipende", Kind: "text"},
		engine.FactInfo{Key: "risks_over_threshold", Name: "Rischi oltre la soglia", Kind: "number", Example: "0"},
	)
	eng.DescribeAction(engine.ActionSchema{Kind: core.ActionAcceptance, Name: "Accettazione del rischio",
		Description: "Usata dal processo dei rischi: submitted apre l'approvazione secondo la politica @risk_acceptance, accepted registra l'accettazione, reopened chiude un'accettazione in corso o scaduta.",
		Fields:      []engine.ActionField{{Key: "ref", Name: "Stadio", Kind: "text", Required: true}}})
	eng.DescribeAction(engine.ActionSchema{Kind: core.ActionIncident, Name: "Momento dell'incidente",
		Description: "Usata dal processo degli incidenti: detected, classified (applica gli schemi di classificazione e genera le notifiche), resolved, closed.",
		Fields:      []engine.ActionField{{Key: "ref", Name: "Stadio", Kind: "text", Required: true}}})
}
