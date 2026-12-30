package report

import (
	"regia/internal/modules/projects"
	"regia/internal/modules/report"
)

// okResponse è la risposta di un'azione senza dati da restituire.
type okResponse struct {
	OK bool `json:"ok"`
}

// panelsResponse sono i pannelli del cruscotto di chi guarda.
type panelsResponse struct {
	Panels []report.PanelPref `json:"panels"`
}

// indicatorListResponse è l'elenco degli indicatori con ciò che serve a mostrare le azioni di configurazione.
type indicatorListResponse struct {
	Items          []*report.IndicatorView `json:"items"`
	CanConfigure   bool                    `json:"can_configure"`
	StarterMissing int                     `json:"starter_missing"`
}

// starterResponse dice quali indicatori del pacchetto di partenza sono stati aggiunti e quanti c'erano già.
type starterResponse struct {
	Added   []string `json:"added"`
	Skipped int      `json:"skipped"`
}

// indicatorSummaryResponse conta gli indicatori attivi per stato, per la riga del cruscotto.
type indicatorSummaryResponse struct {
	Alert        int `json:"alert"`
	Warn         int `json:"warn"`
	OK           int `json:"ok"`
	NoData       int `json:"nodata"`
	Total        int `json:"total"`
	OffThreshold int `json:"off_threshold"`
	// Projects: la persona ha almeno un progetto da seguire nel monitoraggio.
	Projects     bool `json:"projects"`
	CanConfigure bool `json:"can_configure"`
}

// count aggiunge un indicatore con lo stato dato.
func (s *indicatorSummaryResponse) count(status string) {
	switch status {
	case "alert":
		s.Alert++
	case "warn":
		s.Warn++
	case "ok":
		s.OK++
	case "nodata":
		s.NoData++
	}
	s.Total++
	s.OffThreshold = s.Alert + s.Warn
}

// catalogMeasure è una misura del catalogo con i parametri che l'editor deve proporre.
type catalogMeasure struct {
	Name      string                `json:"name"`
	Params    []report.MeasureParam `json:"params"`
	Breakdown bool                  `json:"breakdown"`
	Stock     bool                  `json:"stock"`
}

// indicatorCatalogResponse è il catalogo per l'editor degli indicatori: misure, scelte e valori ammessi.
type indicatorCatalogResponse struct {
	Measures    []catalogMeasure `json:"measures"`
	ReviewTypes []report.Choice  `json:"review_types"`
	Fields      []report.Choice  `json:"fields"`
	Aggregates  []string         `json:"aggregates"`
	Units       []string         `json:"units"`
	Periods     []string         `json:"periods"`
	Directions  []string         `json:"directions"`
}

// qualitySettingsResponse è la soglia dei blocchi di qualità e se chi guarda la può cambiare.
type qualitySettingsResponse struct {
	QualityBlockersMax int  `json:"quality_blockers_max"`
	CanConfigure       bool `json:"can_configure"`
}

// qualityAudit è il dato che il registro conserva della modifica alla soglia.
type qualityAudit struct {
	QualityBlockersMax int `json:"quality_blockers_max"`
}

// monitoringProject è un progetto fuori tolleranza con gli ambiti che lo sono.
type monitoringProject struct {
	projects.PortfolioProject
	// Out: gli ambiti fuori tolleranza (schedule, budget, scope, quality).
	Out []string `json:"out"`
}

// monitoringResponse è il quadro di monitoraggio: indicatori fuori soglia, progetti fuori tolleranza e budget.
type monitoringResponse struct {
	Indicators    []*report.IndicatorView     `json:"indicators"`
	Projects      []monitoringProject         `json:"projects"`
	Budgets       []projects.PortfolioProject `json:"budgets"`
	ProjectsTotal int                         `json:"projects_total"`
}
