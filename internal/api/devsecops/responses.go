package devsecops

import "regia/internal/modules/devsecops"

// Risposte di forma fissa dei gestori DevSecOps. I campi seguono l'ordine alfabetico delle chiavi
// JSON, come le mappe che hanno sostituito, così l'uscita resta identica byte per byte.

// itemsOut è l'elenco semplice; una lista nulla resta `null`.
type itemsOut struct {
	Items any `json:"items"`
}

type idOut struct {
	ID string `json:"id"`
}

type confirmedOut struct {
	Confirmed int `json:"confirmed"`
}

type runOut struct {
	RunID string `json:"run_id"`
}

type secretOut struct {
	Secret string `json:"secret"`
}

type presetsOut struct {
	Presets any `json:"presets"`
}

type okOut struct {
	OK bool `json:"ok"`
}

type servicesOut struct {
	Services any `json:"services"`
}

type versionOut struct {
	Version any `json:"version"`
}

type profileOut struct {
	Profile  any `json:"profile"`
	Versions any `json:"versions"`
}

type validOut struct {
	Problems any  `json:"problems"`
	Valid    bool `json:"valid"`
}

type diffOut struct {
	Changes any `json:"changes"`
	From    any `json:"from"`
	To      any `json:"to"`
}

type adoptionsOut struct {
	Adoptions any `json:"adoptions"`
	Pipeline  any `json:"pipeline"`
}

type checkedOut struct {
	Adoptions any `json:"adoptions"`
	Checked   int `json:"checked"`
}

type policyOut struct {
	Policy     any `json:"policy"`
	Recomputed int `json:"recomputed"`
}

type gatesOut struct {
	CanConfigure bool `json:"can_configure"`
	Items        any  `json:"items"`
}

type pagedOut struct {
	Items any `json:"items"`
	Page  any `json:"page"`
}

type recipesOut struct {
	CanManage  bool `json:"can_manage"`
	Items      any  `json:"items"`
	Strategies any  `json:"strategies"`
}

type formatOut struct {
	Format any `json:"format"`
	Result any `json:"result"`
}

type receiptOut struct {
	Format  any `json:"format"`
	Receipt any `json:"receipt"`
	Result  any `json:"result"`
}

// validationOut è l'esito di una verifica che non registra nulla (chiamata da sessione utente).
type validationOut struct {
	Recorded  bool `json:"recorded"`
	Validated bool `json:"validated"`
}

type moreOut struct {
	Items any  `json:"items"`
	More  bool `json:"more"`
}

type sourcesOut struct {
	Configure any  `json:"configure"`
	Discovery bool `json:"discovery"`
	Edit      any  `json:"edit"`
	Items     any  `json:"items"`
	Readers   any  `json:"readers"`
}

type cveProfileOut struct {
	Gaps     any `json:"gaps"`
	Open     any `json:"open"`
	Profile  any `json:"profile"`
	Services any `json:"services"`
	Unowned  any `json:"unowned"`
}

type proxyConnectorsOut struct {
	AllowPrivate bool `json:"allow_private"`
	Dev          bool `json:"dev"`
	Items        any  `json:"items"`
	Proxy        any  `json:"proxy"`
}

type storingConnectorsOut struct {
	AllowPrivate bool   `json:"allow_private"`
	BaseURL      string `json:"base_url"`
	Dev          bool   `json:"dev"`
	Items        any    `json:"items"`
	Storing      any    `json:"storing"`
}

type serviceNowConnectorsOut struct {
	AllowPrivate bool   `json:"allow_private"`
	BaseURL      string `json:"base_url"`
	Dev          bool   `json:"dev"`
	Items        any    `json:"items"`
	Proxy        any    `json:"proxy"`
}

type profilesOut struct {
	Format       any `json:"format"`
	GitOpsFields any `json:"gitops_fields"`
	Items        any `json:"items"`
	Presets      any `json:"presets"`
	RecordFields any `json:"record_fields"`
}

type dependencyViewOut struct {
	Application any `json:"application"`
	Comparison  any `json:"comparison"`
	Config      any `json:"config"`
	Criticality any `json:"criticality"`
	Locks       any `json:"locks"`
	Path        any `json:"path"`
	Service     any `json:"service"`
}

// historyOut: «page» esce solo con una paginazione, «can_manage» solo nelle campagne (può essere
// false, quindi puntatore), «partial» solo nella vista ridotta delle eccezioni.
type historyOut struct {
	CanManage *bool                  `json:"can_manage,omitempty"`
	Items     any                    `json:"items"`
	Page      *devsecops.HistoryPage `json:"page,omitempty"`
	Partial   bool                   `json:"partial,omitempty"`
}
