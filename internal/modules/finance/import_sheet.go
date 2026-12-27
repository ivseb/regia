package finance

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/importsheet"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Profili
// ---------------------------------------------------------------------

// Le forme del foglio importato, lette dal pacchetto importsheet, che l'API espone con i nomi della finanza.
type (
	// Mapping è la mappatura di un profilo: colonne del file → campi, formati e valori di default.
	Mapping = importsheet.Mapping
	// RowError è un errore di una riga (la riga 1 è l'intestazione).
	RowError = importsheet.RowError
	// PreviewRow è una riga valida come verrà importata.
	PreviewRow = importsheet.PreviewRow
)

// Destinazioni dell'importazione.
const (
	TargetCosts = importsheet.TargetCosts
	TargetHours = importsheet.TargetHours
)

// ImportFieldsFor sono i campi a cui si può mappare una colonna, con l'etichetta (costi se la destinazione è vuota).
func ImportFieldsFor(target string) map[string]string { return importsheet.FieldsFor(target) }

// Profile è una mappatura di colonne salvata con un nome per importare di nuovo fogli dello stesso formato.
type Profile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Target    string    `json:"target"`
	Mapping   Mapping   `json:"mapping"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Profiles elenca i profili del target (costi se vuoto).
func (s *Service) Profiles(ctx context.Context, tx pgx.Tx, target string) ([]Profile, error) {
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

func (s *Service) profile(ctx context.Context, tx pgx.Tx, id string) (*Profile, error) {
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

// ProfileInput è il salvataggio di un profilo di mappatura; Target vuoto vale costi e di un profilo esistente non cambia.
type ProfileInput struct {
	Name    string  `json:"name"`
	Target  string  `json:"target"` // vuoto = costi; di un profilo esistente non cambia
	Mapping Mapping `json:"mapping"`
}

// SaveProfile crea (id vuoto) o sostituisce un profilo di import.
func (s *Service) SaveProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ProfileInput) (*Profile, error) {
	if err := requireWrite(actor); err != nil {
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
		old, err := s.profile(ctx, tx, id)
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
	if err := s.audTyped(ctx, tx, actor, action, "import_profile", id, nil); err != nil {
		return nil, err
	}
	return s.profile(ctx, tx, id)
}

// DeleteProfile elimina un profilo di mappatura; serve il permesso di scrittura sulla finanza, ErrNotFound se non esiste.
func (s *Service) DeleteProfile(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if err := requireWrite(actor); err != nil {
		return err
	}
	n, err := structuresql.New(tx).DeleteProfile(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.ErrNotFound
	}
	return s.audTyped(ctx, tx, actor, "import_profile.delete", "import_profile", id, nil)
}
