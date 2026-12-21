package projects

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects/internal/projectsql"
)

// BriefMatch è un documento già importato che somiglia a quello in arrivo: l'impronta esatta, quella
// dell'estratto e la firma per il confronto approssimato.
type BriefMatch struct {
	ProjectID, Digest, Extract string
	Signature                  []int64
}

// BriefsMatching legge i documenti importati con la stessa impronta, lo stesso estratto o una firma che si
// sovrappone a quella indicata.
func BriefsMatching(ctx context.Context, tx pgx.Tx, digest, extract string, signature []int64) ([]BriefMatch, error) {
	rows, err := projectsql.New(tx).MatchBriefs(ctx, projectsql.MatchBriefsParams{
		Digest: digest, ExtractDigest: extract, Signature: signature,
	})
	if err != nil {
		return nil, err
	}
	var out []BriefMatch
	for _, r := range rows {
		out = append(out, BriefMatch{ProjectID: r.ProjectID, Digest: r.Digest, Extract: r.ExtractDigest, Signature: r.Signature})
	}
	return out, nil
}

// ProjectsOfOrigin dà i progetti che portano già quel riferimento di origine: nei documenti importati o come
// progetto nato da una richiesta di Demand con quella chiave.
func ProjectsOfOrigin(ctx context.Context, tx pgx.Tx, origin string) ([]string, error) {
	ids, err := projectsql.New(tx).ProjectsOfOrigin(ctx, origin)
	if len(ids) == 0 {
		return nil, err
	}
	return ids, err
}

// ProjectTitle è un progetto con il suo titolo.
type ProjectTitle struct{ ID, Title string }

// LiveProjectTitles elenca i progetti non eliminati né in bozza, per riconoscere quelli nati prima dell'importatore.
func LiveProjectTitles(ctx context.Context, tx pgx.Tx) ([]ProjectTitle, error) {
	rows, err := projectsql.New(tx).LiveTitles(ctx)
	if err != nil {
		return nil, err
	}
	var out []ProjectTitle
	for _, r := range rows {
		out = append(out, ProjectTitle{ID: r.EID, Title: r.Title})
	}
	return out, nil
}

// LatestBrief dà la revisione più recente del documento importato del progetto e il suo contenuto in JSON;
// found è falso se il progetto non ha documenti.
func LatestBrief(ctx context.Context, tx pgx.Tx, projectID string) (revision int, content json.RawMessage, found bool, err error) {
	row, err := projectsql.New(tx).LatestBrief(ctx, projectID)
	if err == pgx.ErrNoRows {
		return 0, nil, false, nil
	}
	return int(row.Revision), row.Content, err == nil, err
}

// LockBriefImport serializza, tra tutte le istanze dell'API, la decisione finale dell'importazione.
func LockBriefImport(ctx context.Context, tx pgx.Tx) error {
	return projectsql.New(tx).LockBrief(ctx)
}

// SaveBrief registra una nuova revisione del documento importato del progetto.
func SaveBrief(ctx context.Context, tx pgx.Tx, projectID string, revision int, digest, extract string, signature []int64, content []byte, createdBy string) error {
	return projectsql.New(tx).SaveBrief(ctx, projectsql.SaveBriefParams{
		ProjectID: projectID, Revision: int32(revision), Digest: digest, ExtractDigest: extract,
		Signature: signature, Content: content, CreatedBy: createdBy,
	})
}

// ProjectHasRequirementText dice se il progetto ha già un requisito con quel testo (senza badare a maiuscole e spazi ai bordi).
func ProjectHasRequirementText(ctx context.Context, tx pgx.Tx, projectID, text string) (bool, error) {
	return projectsql.New(tx).HasRequirement(ctx, projectsql.HasRequirementParams{ProjectID: &projectID, Body: text})
}

// ProjectHasWorkPackageFor dice se il progetto ha già un work package per quell'applicazione.
func ProjectHasWorkPackageFor(ctx context.Context, tx pgx.Tx, projectID, applicationID string) (bool, error) {
	return projectsql.New(tx).HasWorkPackage(ctx, projectsql.HasWorkPackageParams{ProjectID: projectID, ApplicationID: &applicationID})
}

// BriefRevision è una revisione del documento importato, con chi l'ha caricata e quando.
type BriefRevision struct {
	Revision int
	When     time.Time
	Who      string
	Content  json.RawMessage
}

// BriefHistory elenca le ultime 25 revisioni del documento importato del progetto, dalla più recente.
func BriefHistory(ctx context.Context, tx pgx.Tx, projectID string) ([]BriefRevision, error) {
	rows, err := projectsql.New(tx).BriefHistory(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var out []BriefRevision
	for _, r := range rows {
		out = append(out, BriefRevision{Revision: int(r.Revision), When: r.CreatedAt, Who: r.Author, Content: r.Content})
	}
	return out, nil
}
