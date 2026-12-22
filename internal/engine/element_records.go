package engine

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/sqlval"
)

// ObjectRoles elenca i ruoli assegnabili agli oggetti, per nome.
func ObjectRoles(ctx context.Context, tx pgx.Tx) ([]NamedKey, error) {
	rows, err := elementsql.New(tx).ListObjectRoles(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]NamedKey, len(rows))
	for i, r := range rows {
		out[i] = NamedKey(r)
	}
	return out, nil
}

// NextElementNumber riserva il numero del nuovo elemento con un lock di riga sullo spazio: il numero non si ripete mai.
// Un tipo con prefisso proprio (IMP-, WP-...) ha la chiave dal contatore del tipo: non consuma il numero dello
// spazio, che altrimenti salterebbe (DEM-12, poi DEM-231), e prende un numero dalla fascia riservata.
func NextElementNumber(ctx context.Context, q *elementsql.Queries, spaceKey string, t *TypeInfo) (spaceID string, number int64, err error) {
	if t.RefPrefix != "" {
		r, err := q.NextSpaceAuxNumber(ctx, elementsql.NextSpaceAuxNumberParams{SpaceKey: spaceKey, TypeID: t.ID, Base: AuxNumberBase})
		return r.ID, r.AssignedNumber, err
	}
	r, err := q.NextSpaceNumber(ctx, elementsql.NextSpaceNumberParams{SpaceKey: spaceKey, TypeID: t.ID})
	return r.ID, r.AssignedNumber, err
}

// JsonObject codifica i campi personalizzati per la colonna jsonb; una mappa assente resta NULL.
func JsonObject(m map[string]any) ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	return json.Marshal(m)
}

// WriteElementContent salva titolo, testo e campi di un elemento e ne alza la versione.
func WriteElementContent(ctx context.Context, tx pgx.Tx, id, memberID, title, body string, fields map[string]any) error {
	raw, err := JsonObject(fields)
	if err != nil {
		return err
	}
	return elementsql.New(tx).UpdateElementContent(ctx, elementsql.UpdateElementContentParams{
		ID: id, Title: title, BodyText: body, Fields: raw, MemberID: sqlval.OptionalString(memberID)})
}

// OptionalInt32 passa un intero facoltativo alle query: assente resta NULL, fuori intervallo è un errore.
func OptionalInt32(p *int) (*int32, error) {
	if p == nil {
		return nil, nil
	}
	v, err := sqlval.Int32(*p)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// valueParams prepara le righe dell'indice dei valori; una lista con più di 32767 valori non entra
// nella colonna smallint dell'ordine.
func valueParams(elementID string, rows []ValueRow) ([]fieldsql.InsertElementValueParams, error) {
	params := make([]fieldsql.InsertElementValueParams, len(rows))
	for i, r := range rows {
		ord, err := sqlval.Int16(r.ord)
		if err != nil {
			return nil, err
		}
		params[i] = fieldsql.InsertElementValueParams{ElementID: elementID, FieldID: r.fieldID, Ord: ord,
			VText: r.text, VNum: r.num, VTs: r.ts, VRef: r.ref}
	}
	return params, nil
}
