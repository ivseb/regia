// Package setup contiene le query dei modelli di avvio e della configurazione guidata di un'organizzazione.
package setup

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/setup/internal/setupsql"
)

// SetModuleEnabled accende o spegne un modulo del tenant corrente.
func SetModuleEnabled(ctx context.Context, tx pgx.Tx, module, memberID string, enabled bool) error {
	return setupsql.New(tx).SetModuleEnabled(ctx, setupsql.SetModuleEnabledParams{Module: module, MemberID: memberID, Enabled: enabled})
}

// RenameTaskType rinomina il tipo task in «Attività» (l'inglese resta «Task») solo se non è già stato
// personalizzato; restituisce quante righe ha cambiato.
func RenameTaskType(ctx context.Context, tx pgx.Tx) (int64, error) {
	return setupsql.New(tx).RenameTaskType(ctx)
}

// BugTypeName legge il nome del tipo bug.
func BugTypeName(ctx context.Context, tx pgx.Tx) (string, error) {
	return setupsql.New(tx).BugTypeName(ctx)
}

// IdeaTypeArchivedAt legge quando il tipo idea è stato archiviato (nil se è attivo); se il tipo non
// esiste torna pgx.ErrNoRows.
func IdeaTypeArchivedAt(ctx context.Context, tx pgx.Tx) (*time.Time, error) {
	return setupsql.New(tx).IdeaTypeArchivedAt(ctx)
}

// RestoreIdeaType ripristina il tipo idea archiviato.
func RestoreIdeaType(ctx context.Context, tx pgx.Tx) error {
	return setupsql.New(tx).RestoreIdeaType(ctx)
}

// LabelIdeaEnglish dà al tipo idea le etichette inglesi se non le ha.
func LabelIdeaEnglish(ctx context.Context, tx pgx.Tx) error {
	return setupsql.New(tx).LabelIdeaEnglish(ctx)
}

// RemoveTypeFields toglie dai tipi indicati i campi indicati (per chiave); restituisce quante righe.
func RemoveTypeFields(ctx context.Context, tx pgx.Tx, typeKeys, fieldKeys []string) (int64, error) {
	return setupsql.New(tx).RemoveTypeFields(ctx, setupsql.RemoveTypeFieldsParams{TypeKeys: typeKeys, FieldKeys: fieldKeys})
}

// FieldName legge il nome di un campo dalla chiave.
func FieldName(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	return setupsql.New(tx).FieldName(ctx, key)
}

// RetiredType è un tipo di partenza che il modello può archiviare.
type RetiredType struct {
	Key, Name       string
	Archived, Empty bool
}

// RetiredTypes dice, per ogni tipo indicato, se è già archiviato e se non ha elementi.
func RetiredTypes(ctx context.Context, tx pgx.Tx, keys []string) ([]RetiredType, error) {
	rows, err := setupsql.New(tx).RetiredTypes(ctx, keys)
	if err != nil {
		return nil, err
	}
	out := make([]RetiredType, len(rows))
	for i, r := range rows {
		out[i] = RetiredType(r)
	}
	return out, nil
}

// ArchiveType archivia il tipo (se non lo è già).
func ArchiveType(ctx context.Context, tx pgx.Tx, key string) error {
	return setupsql.New(tx).ArchiveType(ctx, key)
}

// FirstProcessKey legge la chiave del primo processo non archiviato del tipo.
func FirstProcessKey(ctx context.Context, tx pgx.Tx, typeKey string) (string, error) {
	return setupsql.New(tx).FirstProcessKey(ctx, typeKey)
}

// ArchiveUnusedPhases archivia le fasi del tipo che il flusso non usa più e che non hanno elementi.
func ArchiveUnusedPhases(ctx context.Context, tx pgx.Tx, typeKey string, keepNames []string) error {
	return setupsql.New(tx).ArchiveUnusedPhases(ctx, setupsql.ArchiveUnusedPhasesParams{TypeKey: typeKey, KeepNames: keepNames})
}

// SpaceKeyUsed dice se la chiave è già usata da uno spazio.
func SpaceKeyUsed(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	return setupsql.New(tx).SpaceKeyUsed(ctx, key)
}

// TeamWithSpace è un team trovato per nome con il suo spazio di delivery, se ce l'ha.
type TeamWithSpace struct {
	ID       string
	SpaceID  *string
	SpaceKey *string
}

// FindTeamByName cerca un team non archiviato per nome; se non c'è torna pgx.ErrNoRows.
func FindTeamByName(ctx context.Context, tx pgx.Tx, name string) (TeamWithSpace, error) {
	t, err := setupsql.New(tx).FindTeamByName(ctx, name)
	return TeamWithSpace(t), err
}

// AddTeamMember aggiunge un membro al team, se non c'è già.
func AddTeamMember(ctx context.Context, tx pgx.Tx, teamID, memberID string) error {
	return setupsql.New(tx).AddTeamMember(ctx, setupsql.AddTeamMemberParams{TeamID: teamID, MemberID: memberID})
}

// AddSpaceTypes abilita nello spazio i tipi indicati (per chiave).
func AddSpaceTypes(ctx context.Context, tx pgx.Tx, spaceID string, typeKeys []string) error {
	return setupsql.New(tx).AddSpaceTypes(ctx, setupsql.AddSpaceTypesParams{SpaceID: spaceID, TypeKeys: typeKeys})
}

// UpsertBoardView crea (o aggiorna per chiave di sistema) la vista board dello spazio.
func UpsertBoardView(ctx context.Context, tx pgx.Tx, viewID, name string, settings []byte, spaceID, systemKey string) error {
	return setupsql.New(tx).UpsertBoardView(ctx, setupsql.UpsertBoardViewParams{ID: viewID, Name: name, Settings: settings, SpaceID: spaceID, SystemKey: &systemKey})
}
