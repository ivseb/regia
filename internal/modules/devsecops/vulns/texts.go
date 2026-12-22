package vulns

import "regia/internal/platform/i18n"

// Testi delle azioni in blocco sulle vulnerabilità, nella lingua di chi agisce.
func init() {
	i18n.Register(map[string]i18n.Msg{
		"devsecops.vuln.take_no_write": {
			It: "{count} non prese in carico: non hai la scrittura sulla loro applicazione", En: "{count} not taken: you cannot write on their application",
			OneIt: "{count} non presa in carico: non hai la scrittura sulla sua applicazione", OneEn: "{count} not taken: you cannot write on its application",
		},
	})
}
