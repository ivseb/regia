package admin

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
)

// MemberChoice è una persona attiva tra cui scegliere, per le tendine.
type MemberChoice struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	MemberType  string `json:"member_type"`
	// Email sotto il nome nelle tendine, per distinguere gli omonimi; solo per
	// chi lavora nell'organizzazione, non per richiedenti e ospiti.
	Email string `json:"email,omitempty"`
	// Service: un utente di servizio (ha solo il ruolo «Pipeline»): scrive per conto della pipeline, non è una persona
	// da mettere in un organo.
	Service bool `json:"service,omitempty"`
}

// MemberChoiceFilter restringe l'elenco delle persone tra cui scegliere.
type MemberChoiceFilter struct {
	// Pattern è la ricerca nel nome (già con i caratteri speciali di LIKE protetti); IDs restringe a quelle voci
	// (mai nil); Limit 0 = tutti.
	Pattern   string
	IDs       []string
	Limit     int
	ShowEmail bool
	// OnlyRelated riduce l'elenco a chi ha in comune con Viewer almeno una richiesta leggibile (chi la ha in carico,
	// gli stakeholder, chi vi ha commentato), per i richiedenti del portale.
	OnlyRelated bool
	Viewer      string
}

// MemberChoices elenca le persone attive che rispondono al filtro, per nome.
func MemberChoices(ctx context.Context, tx pgx.Tx, f MemberChoiceFilter) ([]MemberChoice, error) {
	rows, err := membersql.New(tx).MemberChoices(ctx, membersql.MemberChoicesParams{
		Pattern: f.Pattern, Ids: f.IDs, MaxRows: int64(f.Limit), ShowEmail: f.ShowEmail, OnlyRelated: f.OnlyRelated, Viewer: f.Viewer})
	if err != nil {
		return nil, err
	}
	out := make([]MemberChoice, len(rows))
	for i, r := range rows {
		out[i] = MemberChoice(r)
	}
	return out, nil
}
