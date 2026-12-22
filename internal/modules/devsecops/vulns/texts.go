package vulns

import "regia/internal/platform/i18n"

// Testi delle azioni in blocco sulle vulnerabilità, nella lingua di chi agisce.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"devsecops.vuln.take_no_write": {
			It: "{count} non prese in carico: non hai la scrittura sulla loro applicazione", En: "{count} not taken: you cannot write on their application",
			OneIt: "{count} non presa in carico: non hai la scrittura sulla sua applicazione", OneEn: "{count} not taken: you cannot write on its application",
		},
		"devsecops.vuln.second_person": {
			It: "{count} aspettano la conferma di una seconda persona della sicurezza: fino ad allora restano da correggere", En: "{count} are waiting for a second security person to confirm: until then they still have to be fixed",
			OneIt: "{count} aspetta la conferma di una seconda persona della sicurezza: fino ad allora resta da correggere", OneEn: "{count} is waiting for a second security person to confirm: until then it still has to be fixed",
		},
	})
}
