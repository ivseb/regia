package discovery

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/discovery/internal/discoverysql"
	"regia/internal/platform/sqlval"
)

// MarkRead ricorda l'ultima revisione letta dalla persona.
func MarkRead(ctx context.Context, tx pgx.Tx, id string, rev int) error {
	return discoverysql.New(tx).MarkRead(ctx, discoverysql.MarkReadParams{ID: id, Rev: int32(rev)})
}

// SetArchived archivia o ripristina un'area.
func SetArchived(ctx context.Context, tx pgx.Tx, id string, archived bool) error {
	return discoverysql.New(tx).SetArchived(ctx, discoverysql.SetArchivedParams{ID: id, Archived: archived})
}

// DeleteMemberSummaries scarta le sintesi di una persona quando cambia il suo accesso.
func DeleteMemberSummaries(ctx context.Context, tx pgx.Tx, id, member string) error {
	return discoverysql.New(tx).DeleteMemberSummaries(ctx, discoverysql.DeleteMemberSummariesParams{DiscoveryID: id, Member: member})
}

// SourceIsCurrent verifica che la versione indicata sia l'ultima, con la stessa riservatezza e un autore ammesso.
func SourceIsCurrent(ctx context.Context, tx pgx.Tx, id, source string, version int, private, admin bool) (bool, error) {
	v, err := sqlval.Int32(version)
	if err != nil {
		return false, err
	}
	return discoverysql.New(tx).SourceIsCurrent(ctx, discoverysql.SourceIsCurrentParams{DiscoveryID: id, ID: source, Version: v, Private: private, Admin: admin})
}

// DuplicateSource cerca una fonte con lo stesso contenuto e la stessa riservatezza.
func DuplicateSource(ctx context.Context, tx pgx.Tx, id, digest string, private bool) (string, error) {
	return discoverysql.New(tx).DuplicateSource(ctx, discoverysql.DuplicateSourceParams{DiscoveryID: id, Digest: digest, Private: private})
}

// InsertSource aggiunge una versione della fonte; l'autore resta quello della prima versione.
func InsertSource(ctx context.Context, tx pgx.Tx, id, source string, version int, title, kind, body, digest string, private bool) error {
	v, err := sqlval.Int32(version)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).InsertSource(ctx, discoverysql.InsertSourceParams{DiscoveryID: id, ID: source, Version: v, Title: title, Kind: kind, Body: body, Digest: digest, Private: private})
}

// HasVision dice se l'area ha già una Vision.
func HasVision(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	return discoverysql.New(tx).HasVision(ctx, id)
}

// LatestNoteState legge versione e conferma dell'ultima versione di una nota.
func LatestNoteState(ctx context.Context, tx pgx.Tx, id, note, kind string) (version int, confirmed bool, err error) {
	r, err := discoverysql.New(tx).LatestNoteState(ctx, discoverysql.LatestNoteStateParams{DiscoveryID: id, ID: note, Kind: kind})
	return int(r.Version), r.Confirmed, err
}

// PublicSourceExists controlla che un riferimento «id:versione» punti a una fonte non riservata.
func PublicSourceExists(ctx context.Context, tx pgx.Tx, id, ref string) (bool, error) {
	return discoverysql.New(tx).PublicSourceExists(ctx, discoverysql.PublicSourceExistsParams{DiscoveryID: id, Ref: ref})
}

// InsertNote aggiunge una versione della nota.
func InsertNote(ctx context.Context, tx pgx.Tx, id, note string, version int, kind string, content Proposal) error {
	doc, err := json.Marshal(content)
	if err != nil {
		return err
	}
	return discoverysql.New(tx).InsertNote(ctx, discoverysql.InsertNoteParams{DiscoveryID: id, ID: note, Version: int32(version), Kind: kind, Content: doc})
}

// Touch alza la revisione dell'area e ne aggiorna la data di modifica.
func Touch(ctx context.Context, tx pgx.Tx, id string) error {
	return discoverysql.New(tx).Touch(ctx, id)
}

// ApplicationCapabilityRef trova la capacità verificata, collegata all'applicazione, con quel titolo.
func ApplicationCapabilityRef(ctx context.Context, tx pgx.Tx, application, capability string) (string, error) {
	return discoverysql.New(tx).ApplicationCapabilityRef(ctx, discoverysql.ApplicationCapabilityRefParams{Application: application, Capability: capability})
}
