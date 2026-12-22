package devboard

import "time"

// EnvColumn è un ambiente, nell'ordine del catalogo (ordinal) e poi per nome.
type EnvColumn struct {
	Name       string `json:"name"`
	Production bool   `json:"production"`
}

// EnvMatrix è la matrice applicazioni × ambienti.
type EnvMatrix struct {
	Envs        []EnvColumn `json:"envs"`
	Apps        []MatrixApp `json:"apps"`
	HasBranches bool        `json:"has_branches"`
	// HasPublished: almeno un servizio ha una versione pubblicata che non gira in nessun ambiente.
	HasPublished bool `json:"has_published"`
	Truncated    bool `json:"truncated"`
	// NoData sono le applicazioni del catalogo (negli stessi filtri) senza deploy né analisi:
	// non hanno righe nella matrice, ma chi guarda deve sapere che esistono.
	NoData []MatrixAppRef `json:"no_data"`
	// Temporary: gli ambienti temporanei, fuori dalle colonne e dai numeri.
	Temporary []TemporaryEnv `json:"temporary"`
}

// MatrixAppRef è un'applicazione nominata fuori dalla matrice.
type MatrixAppRef struct {
	Ref    string `json:"ref"`
	Title  string `json:"title"`
	Origin string `json:"origin"`
}

// MatrixApp è un'applicazione con i suoi servizi. ID vuoto: servizi senza applicazione.
type MatrixApp struct {
	ID       string          `json:"id"`
	Ref      *string         `json:"ref"`
	Title    string          `json:"title"`
	TeamID   *string         `json:"team_id"`
	Team     *string         `json:"team"`
	Origin   string          `json:"origin"` // internal | third_party
	Services []MatrixService `json:"services"`
}

// MatrixService è una riga della matrice: le celle sono per nome dell'ambiente.
type MatrixService struct {
	ID       string                 `json:"id"`
	Name     string                 `json:"name"`
	Cells    map[string]*MatrixCell `json:"cells"`
	Branches []BranchCell           `json:"branches"`
	// Published è l'ultima versione pubblicata (rilascio senza ambiente), con le sue CVE: non vuol
	// dire installata. Nil se il servizio non ne ha, se quella versione gira già in un ambiente o se ciò
	// che gira è arrivato dopo.
	Published *MatrixCell `json:"published"`
}

// MatrixCell è la versione che gira in un ambiente. Senza analisi di quella versione Analyzed è
// falso e i conteggi sono zero: «mai analizzata», non «pulita».
type MatrixCell struct {
	Version         string        `json:"version"`
	Since           time.Time     `json:"since"`
	ReleaseID       *string       `json:"release_id"`
	Analyzed        bool          `json:"analyzed"`
	ScannedAt       *time.Time    `json:"scanned_at"`
	Critical        int           `json:"critical"`
	High            int           `json:"high"`
	KEV             int           `json:"kev"`
	FixableCritical int           `json:"fixable_critical"`
	Failed          *FailedDeploy `json:"failed"`
	// OtherScan c'è solo se questa versione non è mai stata analizzata ma un'altra sì: l'ultima
	// analisi del servizio, di una versione diversa (per esempio un tag senza rilascio).
	OtherScan *OtherScan `json:"other_scan"`
	// Source: chi ha detto che gira qui (gitops, pipeline, manual, release); SignalAt: l'ultimo segnale.
	Source   string     `json:"source"`
	SignalAt *time.Time `json:"signal_at"`
	Health   string     `json:"health"` // healthy | degraded | unknown | ""
	URL      *string    `json:"url"`
	Exposure string     `json:"exposure"`
	// Waiting: una versione approvata e non ancora installata. Con Version vuota non gira ancora niente.
	Waiting *WaitingCell `json:"waiting"`
	// Behind: l'ambiente precedente del percorso ha una versione più nuova di questa. Hotfix: questa versione viene
	// da un ramo che al principale non è mai tornato, quindi l'ambiente precedente non ce l'ha.
	Behind string `json:"behind"`
	Hotfix string `json:"hotfix"`
}

// WaitingCell è una versione approvata che in un ambiente non c'è ancora.
type WaitingCell struct {
	Version    string     `json:"version"`
	At         time.Time  `json:"at"`
	ApprovedAt *time.Time `json:"approved_at"`
	Note       string     `json:"note"`
}

// OtherScan è l'ultima analisi di un servizio fatta su una versione diversa da quella che gira.
type OtherScan struct {
	Version   string    `json:"version"`
	ScannedAt time.Time `json:"scanned_at"`
}

// FailedDeploy è un deploy fallito dopo quello che gira: nell'ambiente gira ancora la versione
// precedente.
type FailedDeploy struct {
	Version string    `json:"version"`
	At      time.Time `json:"at"`
}

// BranchCell è l'ultima analisi di un ramo: cosa sta arrivando, fuori dai numeri degli ambienti.
type BranchCell struct {
	Branch    string    `json:"branch"`
	Version   string    `json:"version"`
	ScannedAt time.Time `json:"scanned_at"`
	Critical  int       `json:"critical"`
	High      int       `json:"high"`
}

// MatrixFilter restringe la matrice. Mine: le applicazioni dei team di chi guarda.
type MatrixFilter struct {
	ApplicationReleases bool `json:"-"`
	Team                string
	Application         string
	Mine                bool
	Q                   string
	// Origin: third_party, internal o vuoto (tutte), come in VulnFilter.
	Origin string
}

// branchDays: le analisi dei rami più vecchie non si mostrano.
const branchDays = 60

// maxBranches per servizio, le più recenti.
const maxBranches = 6
