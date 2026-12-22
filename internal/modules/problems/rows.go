package problems

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/problems/internal/problemsql"
	"regia/internal/platform/clip"
)

// derivedRow è la riga comune delle quattro letture dei collegamenti registrati dagli altri moduli:
// le query hanno colonne identiche, quindi una conversione di tipo basta.
type derivedRow = problemsql.FindingDerivedLinksRow

// optionalTrim passa NULL per un testo vuoto o fatto solo di spazi; il valore, se c'è, resta com'è.
func optionalTrim(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

// problemAudit è il contenuto del registro per i collegamenti a un lavoro.
type problemAudit struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

type relationTarget struct {
	Target string `json:"target"`
}

type relationSource struct {
	Source string `json:"source"`
}

// insertWorkLink registra il collegamento a un elemento di lavoro del team.
func insertWorkLink(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, kind, ref string, sub *subject, task *engine.Element) error {
	return problemsql.New(tx).InsertWorkLink(ctx, problemsql.InsertWorkLinkParams{ID: id, SourceKind: kind, SourceRef: strings.TrimSpace(ref),
		SourceLabel: clip.TrimmedRunes(sub.label, 300), ApplicationID: optionalTrim(sub.app), TargetElementID: &task.ID, TargetRef: task.Key,
		TargetLabel: clip.TrimmedRunes(task.Title, 500), CreatedBy: optionalTrim(actor.MemberID)})
}
