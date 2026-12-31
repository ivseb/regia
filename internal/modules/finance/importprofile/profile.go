// Package importprofile tiene le mappature di colonne salvate con un nome, per importare di nuovo costi e ore da fogli dello stesso
// formato.
package importprofile

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/importsheet"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Profile è una mappatura di colonne salvata con un nome per importare di nuovo fogli dello stesso formato.
type Profile struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Target    string              `json:"target"`
	Mapping   importsheet.Mapping `json:"mapping"`
	UpdatedAt time.Time           `json:"updated_at"`
}

// List elenca i profili del target (costi se vuoto).
func List(ctx context.Context, tx pgx.Tx, target string) ([]Profile, error) {
	target, err := importsheet.NormTarget(target)
	if err != nil {
		return nil, err
	}
	rows, err := structuresql.New(tx).Profiles(ctx, target)
	if err != nil {
		return []Profile{}, err
	}
	out := make([]Profile, 0, len(rows))
	for _, r := range rows {
		p := Profile{ID: r.ID, Name: r.Name, Target: r.Target, UpdatedAt: r.UpdatedAt}
		if err := json.Unmarshal(r.Mapping, &p.Mapping); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Get legge un profilo; un id sconosciuto è un errore sul campo profile_id.
func Get(ctx context.Context, tx pgx.Tx, id string) (*Profile, error) {
	row, err := structuresql.New(tx).GetProfile(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.NotFound("profile_id", "profile", "profilo inesistente")
	}
	if err != nil {
		return nil, err
	}
	p := Profile{ID: row.ID, Name: row.Name, Target: row.Target, UpdatedAt: row.UpdatedAt}
	return &p, json.Unmarshal(row.Mapping, &p.Mapping)
}

// Input è il salvataggio di un profilo di mappatura; Target vuoto vale costi e di un profilo esistente non cambia.
type Input struct {
	Name    string              `json:"name"`
	Target  string              `json:"target"` // vuoto = costi; di un profilo esistente non cambia
	Mapping importsheet.Mapping `json:"mapping"`
}

// Save crea (id vuoto) o sostituisce un profilo di import.
func Save(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in Input) (*Profile, error) {
	if err := canWrite(actor); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, engine.Required("name", "serve un nome")
	}
	target, err := importsheet.NormTarget(in.Target)
	if err != nil {
		return nil, err
	}
	if id != "" { // un profilo esistente tiene il suo target
		old, err := Get(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		target = old.Target
	}
	if err := in.Mapping.Validate(target); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(in.Mapping)
	action := "import_profile.update"
	if id == "" {
		id, action = db.NewID(), "import_profile.create"
		err = structuresql.New(tx).InsertProfile(ctx, structuresql.InsertProfileParams{ID: id, Name: in.Name, Target: target, Mapping: raw,
			CreatedBy: sqlval.OptionalString(actor.MemberID)})
	} else {
		var n int64
		n, err = structuresql.New(tx).UpdateProfile(ctx, structuresql.UpdateProfileParams{ID: id, Name: in.Name, Mapping: raw})
		if err == nil && n == 0 {
			return nil, engine.ErrNotFound
		}
	}
	if err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("name", "esiste già un profilo con questo nome")
		}
		return nil, err
	}
	if err := record(ctx, tx, actor, action, id); err != nil {
		return nil, err
	}
	return Get(ctx, tx, id)
}

// Delete elimina un profilo di mappatura; serve il permesso di scrittura sulla finanza, ErrNotFound se non esiste.
func Delete(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := canWrite(actor); err != nil {
		return err
	}
	n, err := structuresql.New(tx).DeleteProfile(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return record(ctx, tx, actor, "import_profile.delete", id)
}

func canWrite(a engine.Actor) error {
	if !a.Has(rbac.FinanceWrite) {
		return engine.ErrForbidden
	}
	return nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, id string) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "import_profile", EntityID: id, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, nil)
}
