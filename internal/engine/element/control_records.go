package element

import (
	"regia/internal/engine/config"
)

// Record è la versione tipizzata di payload per le scritture che non aggiungono chiavi dinamiche.
func (r *RuleRun) Record() config.RuleRunRecord {
	return config.RuleRunRecord{Rule: r.Rule.Name, Key: r.Rule.Key, Event: r.Event, Version: r.Version,
		ProcessID: r.ProcessID, Occurrence: r.Occurrence, System: r.System}
}
