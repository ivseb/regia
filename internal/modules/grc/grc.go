// Package grc è la parte "conformità" del GRC:
//   - cataloghi normativi del tenant come dati, versionati, importabili ed esportabili in
//     OSCAL, CSV e JSON, con i pacchetti di partenza (DORA, NIS2, ISO/IEC 27001 Annex A,
//     GDPR, una struttura vuota per AgID/ACN) e le corrispondenze tra normative;
//   - controlli interni (elemento "control") che coprono requisiti di più normative: una
//     evidenza vale una volta sola per tutte;
//   - applicabilità di requisiti e controlli a perimetri (tenant, entità legale,
//     applicazione, processo), decisa a mano o da regole sui fatti degli elementi;
//   - evidenze manuali o automatiche, con validità, scadenza e firma di chi le valida; le
//     verifiche dei requisiti di progetto collegati a un requisito normativo valgono come
//     evidenze dei controlli che lo coprono;
//   - copertura per normativa e per applicazione, fino all'evidenza, e pacchetto per l'audit.
//
// Rischi, fornitori ICT e incidenti con le notifiche sono un modulo separato.
package grc

import (
	"embed"
	"time"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
)

//go:embed starter/*.json
var starters embed.FS

// Register collega il modulo al motore: fatti del controllo e dell'applicazione, pacchetto
// di partenza del processo del controllo.
func Register(eng *engine.Service) *Service {
	core.RegisterDeadlines()
	s := newService()
	*s.coreService = core.Service{Eng: eng, Now: time.Now}
	// Date per le automazioni a tempo (at:<data>:<giorni>, docs/development/automations.md).
	eng.DescribeDate(core.EvidenceType, "evidence.expiry", "Scadenza dell'evidenza",
		`select element_id, valid_until as at from ext_evidence where valid_until is not null`)
	eng.DescribeDate(core.ControlType, "evidence.next_expiry", "Prossima scadenza delle evidenze valide",
		`select g.control_element_id as element_id, min(ev.valid_until) as at
		 from grc_evidence_controls g join ext_evidence ev on ev.element_id = g.evidence_element_id
		 where ev.status = 'valid' and ev.valid_until > now() - interval '30 days'
		 group by g.control_element_id`)
	eng.Facts(core.ControlType, s.ControlFacts)
	eng.Facts(core.AppType, s.AppFacts, "regulations")
	eng.FactModule(core.AppType, modules.GRC, "regulations")
	eng.InputFacts(core.ControlType, "owner", "frequency", "effectiveness")
	// Controlli ed evidenze li legge chi legge la conformità, anche dalla ricerca e dalla scheda dell'elemento. Chi legge
	// i rischi apre anche i controlli, che li mitigano, ma non il resto della conformità.
	engine.ProtectType(core.ControlType, rbac.GRCRead, rbac.RiskRead)
	engine.ProtectType(core.EvidenceType, rbac.GRCRead)
	eng.DescribeFacts(core.ControlType,
		engine.FactInfo{Key: "owner", Name: "Responsabile del controllo", Kind: "text"},
		engine.FactInfo{Key: "frequency", Name: "Frequenza di verifica", Kind: "text", Values: []string{"continuous", "monthly", "quarterly", "semiannual", "annual", "biennial"}, ValueNames: core.FrequencyNames()},
		engine.FactInfo{Key: "effectiveness", Name: "Efficacia", Kind: "text", Values: []string{"not_assessed", "effective", "partial", "ineffective"}, ValueNames: core.EffectivenessNames},
		engine.FactInfo{Key: "requirements", Name: "Requisiti normativi coperti", Kind: "number", Example: "4"},
		engine.FactInfo{Key: "regulations", Name: "Normative coperte", Kind: "text", Example: "dora, iso27001"},
		engine.FactInfo{Key: "valid_evidence", Name: "Evidenze valide", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "expiring_evidence", Name: "Evidenze in scadenza", Kind: "number", Example: "0"},
	)
	eng.DescribeFacts(core.AppType,
		engine.FactInfo{Key: "regulations", Name: "Normative a cui è soggetta (conformità)", Kind: "text", Example: "dora, gdpr"},
	)
	raw, err := starters.ReadFile("starter/control_standard.json")
	if err != nil {
		panic(err)
	}
	eng.Starter(raw)
	return s
}
