// Package result ha la forma di ciò che trova uno strumento di sicurezza, uguale per chi la manda e per chi la riceve.
// Usa solo la libreria standard: entra nel comando regia-ci, che non deve portarsi dietro il server.
package result

// Vulnerability è una vulnerabilità trovata in un artefatto.
type Vulnerability struct {
	ID       string   `json:"id"` // CVE-… o GHSA-…
	Aliases  []string `json:"aliases,omitempty"`
	Package  string   `json:"package"`
	PURL     string   `json:"purl,omitempty"`
	Version  string   `json:"version,omitempty"`
	FixedIn  string   `json:"fixed_in,omitempty"`
	Severity string   `json:"severity"`        // critical | high | medium | low | unknown
	Layer    string   `json:"layer,omitempty"` // image (base e runtime) | app (dipendenze del codice)
	URL      string   `json:"url,omitempty"`
	// Summary: il titolo o il riassunto dell'avviso, se lo scanner lo riporta (facoltativo).
	Summary string `json:"summary,omitempty"`
	// Exploited: la vulnerabilità è nel catalogo KEV (usata in attacchi nel mondo). EPSS: probabilità di
	// sfruttamento nei prossimi 30 giorni, da 0 a 1. Facoltativi: li danno alcuni scanner (grype).
	Exploited bool     `json:"exploited,omitempty"`
	EPSS      *float64 `json:"epss,omitempty"`
	// Image: l'immagine di base che porta il pacchetto (node:24-alpine), se viene da lì; ImageFile, il Dockerfile che la usa.
	Image     string `json:"image,omitempty"`
	ImageFile string `json:"image_file,omitempty"`
	// ToolState: che cosa ne ha deciso chi usa lo strumento (not_exploitable, confirmed…). Regia lo mostra e basta.
	ToolState string `json:"tool_state,omitempty"`
}

// CodeFinding è un rilievo che non riguarda una libreria: un segreto, un errore nel codice o nella
// configurazione, una licenza. Il valore di un segreto non si manda e non si conserva mai.
type CodeFinding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity,omitempty"` // critical | high | medium | low
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Summary  string `json:"summary,omitempty"`
	URL      string `json:"url,omitempty"`
	// Validity: per un segreto, se funziona ancora (valid, invalid, unknown). Il valore non si manda mai.
	Validity string `json:"validity,omitempty"`
	// Expected e Actual: per una configurazione, che cosa ci dovrebbe essere e che cosa c'è.
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
	Platform string `json:"platform,omitempty"` // Dockerfile, Terraform, Kubernetes…
	Group    string `json:"group,omitempty"`    // l'argomento della regola
	// ToolState: che cosa ne ha deciso chi usa lo strumento (not_exploitable, confirmed…). Regia lo mostra e basta.
	ToolState string `json:"tool_state,omitempty"`
	// Fingerprint: un identificativo che resta lo stesso se la riga si sposta. Facoltativo.
	Fingerprint string `json:"fingerprint,omitempty"`
}
