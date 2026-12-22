package core

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Programmi: il programma
// raggruppa progetti con un obiettivo comune (ext_project.program_id). I suoi numeri sono quelli
// di computeNumbers sulle voci di tutti i suoi progetti, messe in un solo piano: la stessa
// funzione dei progetti, quindi gli stessi conti ovunque. La roadmap è l'elenco dei progetti con
// date, baseline e milestone.
//
// Si vedono solo i progetti che l'attore legge, con i limiti del singolo elemento come il piano.

// RoleProgramManager: chi governa il programma (projects.md §5): mette i progetti nel programma.
const RoleProgramManager = "program_manager"

// RoleAreaPM è il PM d'area: non unico, assegnabile sul work package, nominato dal referente del team. Sul suo
// work package fa ciò che fa il referente del perimetro (aggiorna avanzamento e date).
const RoleAreaPM = "area_pm"

// CanEditProgram dice se l'attore può modificare il programma: chi scrive sull'elemento, il responsabile del programma o il PMO.
func CanEditProgram(ctx context.Context, tx pgx.Tx, actor engine.Actor, programID string) (bool, error) {
	if ok, err := engine.WritesElement(ctx, tx, actor, programID); err != nil || ok {
		return ok, err
	}
	return engine.HasRole(ctx, tx, programID, actor.MemberID, []string{RoleProgramManager, "pmo"})
}
