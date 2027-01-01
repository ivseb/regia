package devboard

import "regia/internal/modules/devsecops/contract"

// PipelineFleetView contiene una pagina di servizi. Total rispetta il filtro
// di stato, Fleet e i contatori per esito descrivono tutto il perimetro.
type PipelineFleetView struct {
	Total   int64             `json:"total"`
	Fleet   int64             `json:"fleet"`
	Failed  int64             `json:"failed"`
	Unknown int64             `json:"unknown"`
	Active  int64             `json:"active"`
	Passed  int64             `json:"passed"`
	Items   []PipelineService `json:"items"`
}

// PipelineService include anche i servizi senza applicazione, controlli
// o rilasci in produzione. Le colonne delle relazioni assenti restano nulle.
type PipelineService struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	Ref              *string                `json:"ref"`
	Title            *string                `json:"title"`
	Team             *string                `json:"team"`
	Repository       *string                `json:"repository"`
	CriticalFunction *bool                  `json:"critical_function"`
	Criticality      *string                `json:"criticality"`
	App              *string                `json:"app"`
	Runs             int64                  `json:"runs"`
	Failed           int64                  `json:"failed"`
	DurationMS       *int64                 `json:"duration_ms"`
	RecoverySeconds  *int64                 `json:"recovery_seconds"`
	Retries          int64                  `json:"retries"`
	At               *string                `json:"at"`
	URL              *string                `json:"url"`
	Commit           *string                `json:"commit"`
	Branch           *string                `json:"branch"`
	Checks           []contract.CheckResult `json:"checks"`
	Status           string                 `json:"status"`
	Version          *string                `json:"version"`
	Environment      *string                `json:"environment"`
	StartedAt        *string                `json:"started_at"`
}

// PipelineHistoryView è la risposta per un singolo servizio. Qui ref indica
// il ramo della pipeline, mentre nel riepilogo identifica l'applicazione.
type PipelineHistoryView struct {
	Total int64         `json:"total"`
	Items []PipelineRun `json:"items"`
}

// PipelineRun raccoglie i controlli di una singola esecuzione sul ramo indicato da Ref.
type PipelineRun struct {
	ID         string                 `json:"id"`
	Commit     string                 `json:"commit"`
	At         string                 `json:"at"`
	Verdict    string                 `json:"verdict"`
	URL        *string                `json:"url"`
	Checks     []contract.CheckResult `json:"checks"`
	DurationMS *int64                 `json:"duration_ms"`
	Ref        *string                `json:"ref"`
	RunID      string                 `json:"run_id"`
}

// ExposureView conta una segnalazione una volta per installazione, anche
// se la stessa vulnerabilità è emersa da più analizzatori.
type ExposureView struct {
	Total      int64              `json:"total"`
	Installs   int64              `json:"installs"`
	Unverified int64              `json:"unverified"`
	Open       int64              `json:"open"`
	Accepted   int64              `json:"accepted"`
	KEV        int64              `json:"kev"`
	Overdue    int64              `json:"overdue"`
	Internet   int64              `json:"internet"`
	Items      []ExposureRisk     `json:"items"`
	Suppliers  []SupplierExposure `json:"suppliers"`
}

// ExposureRisk collega un rilievo all’installazione interessata e all’eventuale eccezione.
type ExposureRisk struct {
	ID               string   `json:"id"`
	CVE              *string  `json:"cve"`
	Package          *string  `json:"package"`
	KEV              bool     `json:"kev"`
	EPSS             *float64 `json:"epss"`
	Stage            string   `json:"stage"`
	Severity         string   `json:"severity"`
	DueAt            *string  `json:"due_at"`
	Accepted         bool     `json:"accepted"`
	Until            *string  `json:"until"`
	Name             string   `json:"name"`
	Team             *string  `json:"team"`
	Ref              *string  `json:"ref"`
	Title            *string  `json:"title"`
	CriticalFunction *bool    `json:"critical_function"`
	Criticality      *string  `json:"criticality"`
	ServiceID        string   `json:"service_id"`
	EnvironmentID    string   `json:"environment_id"`
	Environment      string   `json:"environment"`
	Version          string   `json:"version"`
	Exposure         *string  `json:"exposure"`
	Owner            *string  `json:"owner"`
	Overdue          bool     `json:"overdue"`
}

// SupplierExposure aggrega per fornitore i rilievi dei servizi nel perimetro selezionato.
type SupplierExposure struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Services int64  `json:"services"`
	Unknown  int64  `json:"unknown"`
	Issues   int64  `json:"issues"`
	Accepted int64  `json:"accepted"`
	Overdue  int64  `json:"overdue"`
	KEV      int64  `json:"kev"`
}

// DeliveryView lascia RecoverySeconds nullo finché nessun episodio di
// errore si conclude con una consegna riuscita.
type DeliveryView struct {
	Successful      int64  `json:"successful"`
	Reworked        int64  `json:"reworked"`
	Episodes        int64  `json:"episodes"`
	Pending         int64  `json:"pending"`
	RecoverySeconds *int64 `json:"recovery_seconds"`
}
