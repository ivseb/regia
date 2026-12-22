package work

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/work/internal/boardsql"
)

// Contenuti della storia e del registro di audit: chiavi e ordine sono quelli che leggono la scheda e i rapporti.

// epicRefDTO: l'epic (chiave) coinvolta in una voce della storia.
type epicRefDTO struct {
	Epic string `json:"epic"`
}

// keyTitleDTO: chiave e titolo di un elemento, per la storia del genitore.
type keyTitleDTO struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// workPackageKeyDTO: il work package (chiave) nel registro di audit.
type workPackageKeyDTO struct {
	WorkPackage string `json:"work_package"`
}

// assignmentAcceptDTO: team ed epic dell'assegnazione accettata, nel registro di audit.
type assignmentAcceptDTO struct {
	TeamID      string `json:"team_id"`
	EpicID      string `json:"epic_id"`
	WorkPackage bool   `json:"work_package,omitempty"`
}

// carryOverDTO: quanti elementi si spostano alla chiusura dello sprint e dove, nel registro di audit.
type carryOverDTO struct {
	Items int    `json:"items"`
	To    string `json:"to"`
}

// assigneeDTO: il nuovo assegnatario nel registro di audit.
type assigneeDTO struct {
	AssigneeID string `json:"assignee_id"`
}

// memberRefDTO: persona (id e nome) nelle voci della storia.
type memberRefDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// elementRefDTO: elemento (id, chiave e titolo) nelle voci della storia.
type elementRefDTO struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// boardSettingsAuditDTO: swimlane e numero di colonne salvati, nel registro di audit.
type boardSettingsAuditDTO struct {
	Swimlane string `json:"swimlane"`
	Columns  int    `json:"columns"`
}

// boardPublishAuditDTO: modello e numero di colonne pubblicati, nel registro di audit.
type boardPublishAuditDTO struct {
	Model   string `json:"model"`
	Columns int    `json:"columns"`
}

// bulkAuditDTO: l'esito di un comando in blocco nel registro di audit.
type bulkAuditDTO struct {
	Summary   string `json:"summary"`
	Text      string `json:"text"`
	Applied   int    `json:"applied"`
	Blocked   int    `json:"blocked"`
	Unchanged int    `json:"unchanged"`
}

// bulkUndoAuditDTO: l'esito dell'annullamento di un comando in blocco nel registro di audit.
type bulkUndoAuditDTO struct {
	Restored int `json:"restored"`
	Skipped  int `json:"skipped"`
}

// keyDTO: la chiave dell'elemento nel registro di audit.
type keyDTO struct {
	Key string `json:"key"`
}

// keyOfElement è la chiave leggibile di un elemento ("" se non si vede).
func keyOfElement(ctx context.Context, tx pgx.Tx, id string) string {
	r, _ := boardsql.New(tx).ElementKeyTitle(ctx, id)
	return r.Key
}

// dateDTO: una data (AAAA-MM-GG) nella storia della scadenza.
type dateDTO struct {
	Date string `json:"date"`
}

// dueAuditDTO: la scadenza impostata, nel registro di audit.
type dueAuditDTO struct {
	Key string `json:"key"`
	Due string `json:"due"`
}

// labelsAuditDTO: le etichette aggiunte e tolte, nel registro di audit.
type labelsAuditDTO struct {
	Key    string   `json:"key"`
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// labelRenameAuditDTO: il vecchio e il nuovo nome dell'etichetta, nel registro di audit.
type labelRenameAuditDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// labelDeleteAuditDTO: l'etichetta eliminata e da quanti elementi è stata tolta, nel registro di audit.
type labelDeleteAuditDTO struct {
	Name string `json:"name"`
	Uses int64  `json:"uses"`
}

// spaceKeyDTO: spazio e chiave di un elemento nella storia dello spostamento.
type spaceKeyDTO struct {
	Space string `json:"space"`
	Key   string `json:"key"`
}

// moveSpaceAuditDTO: lo spostamento in un altro spazio, nel registro di audit.
type moveSpaceAuditDTO struct {
	FromKey string `json:"from_key"`
	ToKey   string `json:"to_key"`
	From    string `json:"from"`
	To      string `json:"to"`
	Moved   int    `json:"moved"`
}

// typeRefDTO: tipo (nome e chiave) nella storia del cambio di tipo.
type typeRefDTO struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

// changeTypeAuditDTO: il cambio di tipo e di fase, nel registro di audit.
type changeTypeAuditDTO struct {
	Key        string   `json:"key"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	LostFields []string `json:"lost_fields"`
	PhaseFrom  string   `json:"phase_from"`
	PhaseTo    string   `json:"phase_to"`
}
