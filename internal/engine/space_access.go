package engine

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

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

func rightsFrom(actor Actor, restricted bool, perms []string) SpaceRights {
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
func (s *Service) Rights(ctx context.Context, tx pgx.Tx, actor Actor, spaceID string) (SpaceRights, error) {
	row, err := elementsql.New(tx).SpaceAccessRow(ctx, elementsql.SpaceAccessRowParams{SpaceID: spaceID, MemberID: sqlval.OptionalString(actor.MemberID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return SpaceRights{}, ErrNotFound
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

// spaceScope: spazi da nascondere all'attore (riservati senza un suo ruolo) e spazi che può
// leggere grazie a un ruolo sullo spazio. Si calcola una volta per ricerca: gli spazi
// interessati sono pochi (indice parziale sugli spazi riservati).
type spaceScope struct {
	hidden, granted []string
	// confHidden: radici delle richieste riservate che l'attore non vede (confidentiality.go).
	confHidden []string
	// typeHidden: tipi che l'attore non legge per permesso (type_reads.go); restano gli elementi in cui è coinvolto.
	typeHidden []string
}

func (s *Service) scopeOf(ctx context.Context, tx pgx.Tx, actor Actor) (spaceScope, error) {
	var sc spaceScope
	var err error
	if sc.confHidden, err = ConfHidden(ctx, tx, actor); err != nil {
		return sc, err
	}
	if sc.typeHidden, err = hiddenTypeIDs(ctx, tx, actor); err != nil {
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
			sc.hidden = append(sc.hidden, row.ID)
		case r.Read && !actor.Has("element.read"):
			sc.granted = append(sc.granted, row.ID)
		}
	}
	return sc, nil
}

// readBySpace applica la regola dello spazio alla lettura: ok = esito deciso dallo spazio
// (concesso o negato), decided = false quando valgono le regole del tenant.
func (s *Service) readBySpace(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (ok, decided bool, err error) {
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

// writeBySpace: scrittura secondo lo spazio. In uno spazio riservato serve un ruolo con
// element.write sullo spazio (o "*"); in uno aperto basta la regola del tenant (canWrite) o
// un ruolo di scrittura sullo spazio.
func (s *Service) writeBySpace(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) (bool, error) {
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
func assignedWrite(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (bool, error) {
	if actor.MemberID == "" || elementID == "" {
		return false, nil
	}
	return elementsql.New(tx).ElementAssignedCan(ctx, elementsql.ElementAssignedCanParams{ElementID: elementID, MemberID: actor.MemberID})
}

// HiddenSpaces restituisce gli spazi esclusi per le letture aggregate di chi ha element.read.
func (s *Service) HiddenSpaces(ctx context.Context, tx pgx.Tx, actor Actor) ([]string, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, ErrForbidden
	}
	sc, err := s.scopeOf(ctx, tx, actor)
	return sc.hidden, err
}
