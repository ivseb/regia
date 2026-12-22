package visibility

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/platform/sqlval"
)

// Accesso per spazio (migrazione 0026). Uno spazio può essere riservato
// (spaces.settings.access = "restricted"): allora lo leggono e lo scrivono solo i ruoli
// assegnati sullo spazio (role_assignments.space_id, diretti o tramite gruppo) e
// l'amministratore del tenant. Uno spazio aperto segue i permessi del tenant; i ruoli sullo
// spazio li estendono (un lettore del tenant che scrive solo in DOC). Vale per ogni kind di
// spazio; oggi lo usano gli spazi di documentazione.

// SpaceRights sono i diritti dell'attore su uno spazio.
type SpaceRights struct {
	Restricted bool `json:"restricted"`
	Read       bool `json:"read"`
	Write      bool `json:"write"`
	// Admin: amministratore del tenant ("*"), anche se l'attore è sintetico (stesso membro).
	Admin bool `json:"admin"`
}

func rightsFrom(actor core.Actor, restricted bool, perms []string) SpaceRights {
	r := SpaceRights{Restricted: restricted}
	r.Admin = actor.Has("*") || slices.Contains(perms, "*")
	spaceRead := slices.ContainsFunc(perms, func(p string) bool { return p == "element.read" || p == "element.write" })
	spaceWrite := slices.Contains(perms, "element.write")
	r.Read = r.Admin || spaceRead || (!restricted && actor.Has("element.read"))
	r.Write = r.Admin || spaceWrite || (!restricted && actor.Has("element.write"))
	// Senza membro (job di sistema con permessi espliciti) vale ciò che l'attore dichiara.
	if actor.MemberID == "" {
		r.Read = r.Read || actor.Has("element.read")
		r.Write = r.Write || actor.Has("element.write")
	}
	return r
}

// Rights calcola i diritti dell'attore sullo spazio (id).
func (s *Service) Rights(ctx context.Context, tx pgx.Tx, actor core.Actor, spaceID string) (SpaceRights, error) {
	row, err := elementsql.New(tx).SpaceAccessRow(ctx, elementsql.SpaceAccessRowParams{SpaceID: spaceID, MemberID: sqlval.OptionalString(actor.MemberID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return SpaceRights{}, core.ErrNotFound
	}
	if err != nil {
		return SpaceRights{}, err
	}
	restricted, perms, team := row.Restricted, row.Perms, row.Team
	r := rightsFrom(actor, restricted, perms)
	// Lo spazio di un team sta nell'unità del team: chi ha un incarico su quell'unità ci lavora.
	if team != nil && !restricted {
		r.Read = r.Read || actor.HasOn("element.read", *team) || actor.HasOn("element.write", *team)
		r.Write = r.Write || actor.HasOn("element.write", *team)
	}
	return r, nil
}

// SpaceScope: spazi da nascondere all'attore (riservati senza un suo ruolo) e spazi che può
// leggere grazie a un ruolo sullo spazio. Si calcola una volta per ricerca: gli spazi
// interessati sono pochi (indice parziale sugli spazi riservati).
type SpaceScope struct {
	Hidden, Granted []string
	// ConfHidden: radici delle richieste riservate che l'attore non vede (confidentiality.go).
	ConfHidden []string
	// TypeHidden: tipi che l'attore non legge per permesso (type_reads.go); restano gli elementi in cui è coinvolto.
	TypeHidden []string
}

// ScopeOf calcola gli spazi che l'attore non vede e quelli che legge grazie a un ruolo.
func (s *Service) ScopeOf(ctx context.Context, tx pgx.Tx, actor core.Actor) (SpaceScope, error) {
	var sc SpaceScope
	var err error
	if sc.ConfHidden, err = ConfHidden(ctx, tx, actor); err != nil {
		return sc, err
	}
	if sc.TypeHidden, err = hiddenTypeIDs(ctx, tx, actor); err != nil {
		return sc, err
	}
	if actor.Has("*") {
		return sc, nil
	}
	rows, err := elementsql.New(tx).ListScopedSpaces(ctx, sqlval.OptionalString(actor.MemberID))
	if err != nil {
		return sc, err
	}
	for _, row := range rows {
		r := rightsFrom(actor, row.Restricted, row.Perms)
		switch {
		case !r.Read && row.Restricted:
			sc.Hidden = append(sc.Hidden, row.ID)
		case r.Read && !actor.Has("element.read"):
			sc.Granted = append(sc.Granted, row.ID)
		}
	}
	return sc, nil
}

// readBySpace applica la regola dello spazio alla lettura: ok = esito deciso dallo spazio
// (concesso o negato), decided = false quando valgono le regole del tenant.
func (s *Service) readBySpace(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (ok, decided bool, err error) {
	if actor.Has("*") {
		return true, true, nil
	}
	row, err := elementsql.New(tx).ElementSpaceAccess(ctx, elementsql.ElementSpaceAccessParams{
		ElementID: elementID, MemberID: sqlval.OptionalString(actor.MemberID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, true, nil
	}
	if err != nil {
		return false, true, err
	}
	restricted, perms := row.Restricted, row.Perms
	r := rightsFrom(actor, restricted, perms)
	switch {
	case restricted:
		return r.Read, true, nil
	case r.Read && len(perms) > 0:
		return true, true, nil
	}
	return false, false, nil
}

// WriteBySpace: scrittura secondo lo spazio. In uno spazio riservato serve un ruolo con
// element.write sullo spazio (o "*"); in uno aperto basta la regola del tenant (canWrite) o
// un ruolo di scrittura sullo spazio.
func (s *Service) WriteBySpace(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (bool, error) {
	if actor.Has("*") {
		return true, nil
	}
	if actor.Person && !actor.Has("tenant.admin") && el.ID != "" {
		ok, err := elementsql.New(tx).ProgramAllowsEdit(ctx, elementsql.ProgramAllowsEditParams{ElementID: el.ID, MemberID: actor.MemberID})
		if err != nil || !ok {
			return false, err
		}
	}
	r, err := s.Rights(ctx, tx, actor, el.SpaceID)
	if err != nil {
		return false, err
	}
	if r.Restricted {
		return r.Write, nil
	}
	if canWrite(actor, el) || r.Write {
		return true, nil
	}
	return assignedWrite(ctx, tx, actor, el.ID)
}

// assignedWrite: un incarico sull'elemento o su un suo contenitore con un ruolo che modifica.
func assignedWrite(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (bool, error) {
	if actor.MemberID == "" || elementID == "" {
		return false, nil
	}
	return elementsql.New(tx).ElementAssignedCan(ctx, elementsql.ElementAssignedCanParams{ElementID: elementID, MemberID: actor.MemberID})
}

// HiddenSpaces restituisce gli spazi esclusi per le letture aggregate di chi ha element.read.
func (s *Service) HiddenSpaces(ctx context.Context, tx pgx.Tx, actor core.Actor) ([]string, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, core.ErrForbidden
	}
	sc, err := s.ScopeOf(ctx, tx, actor)
	return sc.Hidden, err
}
