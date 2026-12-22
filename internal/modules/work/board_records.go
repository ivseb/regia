package work

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/work/internal/boardsql"
)

// Contenuti della storia e del registro di audit: chiavi e ordine sono quelli che leggono la scheda e i rapporti.

// EpicRefDTO: l'epic (chiave) coinvolta in una voce della storia.
type EpicRefDTO struct {
	Epic string `json:"epic"`
}

// KeyTitleDTO: chiave e titolo di un elemento, per la storia del genitore.
type KeyTitleDTO struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// WorkPackageKeyDTO: il work package (chiave) nel registro di audit.
type WorkPackageKeyDTO struct {
	WorkPackage string `json:"work_package"`
}

// AssignmentAcceptDTO: team ed epic dell'assegnazione accettata, nel registro di audit.
type AssignmentAcceptDTO struct {
	TeamID      string `json:"team_id"`
	EpicID      string `json:"epic_id"`
	WorkPackage bool   `json:"work_package,omitempty"`
}

// CarryOverDTO: quanti elementi si spostano alla chiusura dello sprint e dove, nel registro di audit.
type CarryOverDTO struct {
	Items int    `json:"items"`
	To    string `json:"to"`
}

// AssigneeDTO: il nuovo assegnatario nel registro di audit.
type AssigneeDTO struct {
	AssigneeID string `json:"assignee_id"`
}

// MemberRefDTO: persona (id e nome) nelle voci della storia.
type MemberRefDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ElementRefDTO: elemento (id, chiave e titolo) nelle voci della storia.
type ElementRefDTO struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// BoardSettingsAuditDTO: swimlane e numero di colonne salvati, nel registro di audit.
type BoardSettingsAuditDTO struct {
	Swimlane string `json:"swimlane"`
	Columns  int    `json:"columns"`
}

// BoardPublishAuditDTO: modello e numero di colonne pubblicati, nel registro di audit.
type BoardPublishAuditDTO struct {
	Model   string `json:"model"`
	Columns int    `json:"columns"`
}

// BulkAuditDTO: l'esito di un comando in blocco nel registro di audit.
type BulkAuditDTO struct {
	Summary   string `json:"summary"`
	Text      string `json:"text"`
	Applied   int    `json:"applied"`
	Blocked   int    `json:"blocked"`
	Unchanged int    `json:"unchanged"`
}

// BulkUndoAuditDTO: l'esito dell'annullamento di un comando in blocco nel registro di audit.
type BulkUndoAuditDTO struct {
	Restored int `json:"restored"`
	Skipped  int `json:"skipped"`
}

// KeyDTO: la chiave dell'elemento nel registro di audit.
type KeyDTO struct {
	Key string `json:"key"`
}

// KeyOfElement è la chiave leggibile di un elemento ("" se non si vede).
func KeyOfElement(ctx context.Context, tx pgx.Tx, id string) string {
	r, _ := boardsql.New(tx).ElementKeyTitle(ctx, id)
	return r.Key
}

// DateDTO: una data (AAAA-MM-GG) nella storia della scadenza.
type DateDTO struct {
	Date string `json:"date"`
}

// DueAuditDTO: la scadenza impostata, nel registro di audit.
type DueAuditDTO struct {
	Key string `json:"key"`
	Due string `json:"due"`
}

// LabelsAuditDTO: le etichette aggiunte e tolte, nel registro di audit.
type LabelsAuditDTO struct {
	Key    string   `json:"key"`
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// LabelRenameAuditDTO: il vecchio e il nuovo nome dell'etichetta, nel registro di audit.
type LabelRenameAuditDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// LabelDeleteAuditDTO: l'etichetta eliminata e da quanti elementi è stata tolta, nel registro di audit.
type LabelDeleteAuditDTO struct {
	Name string `json:"name"`
	Uses int64  `json:"uses"`
}

// SpaceKeyDTO: spazio e chiave di un elemento nella storia dello spostamento.
type SpaceKeyDTO struct {
	Space string `json:"space"`
	Key   string `json:"key"`
}

// MoveSpaceAuditDTO: lo spostamento in un altro spazio, nel registro di audit.
type MoveSpaceAuditDTO struct {
	FromKey string `json:"from_key"`
	ToKey   string `json:"to_key"`
	From    string `json:"from"`
	To      string `json:"to"`
	Moved   int    `json:"moved"`
}

// TypeRefDTO: tipo (nome e chiave) nella storia del cambio di tipo.
type TypeRefDTO struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

// ChangeTypeAuditDTO: il cambio di tipo e di fase, nel registro di audit.
type ChangeTypeAuditDTO struct {
	Key        string   `json:"key"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	LostFields []string `json:"lost_fields"`
	PhaseFrom  string   `json:"phase_from"`
	PhaseTo    string   `json:"phase_to"`
}
