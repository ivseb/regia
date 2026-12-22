package admin

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/rolesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/separation"
)

// Separazione dei compiti sui ruoli d'organizzazione: quali coppie di ruoli non stanno sulla stessa
// persona e se un incarico che le mette insieme si assegna con un avviso o si blocca. Chi amministra
// passa dal blocco solo con la motivazione (override): resta nel registro dell'incarico.

// checkSeparation controlla l'incarico d'organizzazione che si sta per creare. Restituisce gli avvisi;
// con il blocco attivo e senza motivazione è un errore 422 con i nomi dei ruoli.
func checkSeparation(ctx context.Context, tx pgx.Tx, roleID, memberID, groupID, override string, payload *roleAssignedPayload) ([]separation.Warning, error) {
	cs, err := separation.Check(ctx, tx, roleID, separation.Holder{MemberID: memberID, GroupID: groupID}, separation.Scope{})
	if err != nil || len(cs) == 0 {
		return []separation.Warning{}, err
	}
	mode, err := separation.Mode(ctx, tx)
	if err != nil {
		return nil, err
	}
	warnings := separation.Warnings(cs)
	if mode == separation.ModeBlock {
		if override == "" {
			roles, members := separation.Names(cs)
			return nil, &Error{Status: 422, Code: "validation.separation.blocked", Field: "role_id",
				Msg: "i ruoli " + roles + " sono incompatibili per " + members + ": l'organizzazione non consente di assegnarli insieme",
				// Params è per definizione una mappa: i valori variabili del messaggio per la traduzione.
				Params: map[string]any{"roles": roles, "members": members, "can_override": true}}
		}
		payload.SeparationOverride = override
	}
	payload.SeparationWarnings = warnings
	return warnings, nil
}

// SeparationView è l'impostazione dell'organizzazione e le coppie di ruoli incompatibili.
type SeparationView struct {
	Mode  string      `json:"mode"`
	Pairs [][2]string `json:"pairs"`
}

// Separation legge la regola dell'organizzazione e le coppie dichiarate.
func (s *Service) Separation(ctx context.Context, tenantID string) (*SeparationView, error) {
	out := &SeparationView{Pairs: [][2]string{}}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		var err error
		if out.Mode, err = separation.Mode(ctx, tx); err != nil {
			return err
		}
		rows, err := rolesql.New(tx).RoleIncompatiblePairs(ctx)
		if err != nil {
			return err
		}
		out.Pairs = make([][2]string, len(rows))
		for i, r := range rows {
			out.Pairs[i] = [2]string{r.RoleA, r.RoleB}
		}
		return nil
	})
	return out, err
}

// SetSeparationMode sceglie fra avviso e blocco.
func (s *Service) SetSeparationMode(ctx context.Context, a Actor, mode string) error {
	if mode != separation.ModeWarn && mode != separation.ModeBlock {
		return invalid("mode", "scegli avviso o blocco")
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		return separation.SetMode(ctx, tx, a.event(), mode)
	})
}

// SetRoleIncompatible sostituisce l'elenco dei ruoli incompatibili con quello dato.
func (s *Service) SetRoleIncompatible(ctx context.Context, a Actor, roleID string, others []string) error {
	if !ValidID(roleID) {
		return ErrNotFound
	}
	for _, o := range others {
		if !ValidID(o) {
			return invalid("role_ids", "ruolo inesistente")
		}
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		n, err := rolesql.New(tx).CountRolesByID(ctx, rolesql.CountRolesByIDParams{RoleID: roleID, Others: others})
		if err != nil {
			return err
		}
		if want := 1 + len(distinct(others, roleID)); int(n) != want {
			return invalid("role_ids", "ruolo inesistente")
		}
		return separation.SetIncompatible(ctx, tx, a.event(), roleID, others)
	})
}

func distinct(ids []string, except string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		if id != except {
			m[id] = true
		}
	}
	return m
}

// event è l'evento di registro con l'attore, da completare con azione e dati.
func (a Actor) event() audit.Event {
	return audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}
}
