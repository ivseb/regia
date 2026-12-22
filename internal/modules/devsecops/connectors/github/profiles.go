package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/strictjson"
)

// Profili di pipeline: configurazione versionata per tenant (tabelle pipeline_profiles e
// pipeline_profile_versions, migrazione 0025). Ogni salvataggio con una definizione
// diversa è una nuova versione; le integrazioni usano sempre la versione corrente.

// ExportKind identifica il file di export di un profilo.
const ExportKind = "regia.pipeline-profile.export"

// ErrProfileNotFound: il profilo di pipeline non esiste (404).
var ErrProfileNotFound = &Error{Status: 404, Code: "profile.not_found", Msg: "profilo inesistente"}

// Profile è un profilo con la definizione della versione corrente.
type Profile struct {
	ID          string          `json:"id"`
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Preset      *string         `json:"preset"`
	Version     int             `json:"version"`
	Definition  json.RawMessage `json:"definition"`
	UsedBy      []string        `json:"used_by"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// ProfileVersion è una versione nello storico.
type ProfileVersion struct {
	Version   int             `json:"version"`
	Note      string          `json:"note"`
	CreatedAt time.Time       `json:"created_at"`
	CreatedBy *string         `json:"created_by"`
	Def       json.RawMessage `json:"definition,omitempty"`
}

// ProfileInput crea o modifica un profilo. Con Preset (solo alla creazione) la definizione
// parte dal preset.
type ProfileInput struct {
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Preset      string          `json:"preset"`
	Definition  json.RawMessage `json:"definition"`
	Note        string          `json:"note"`
}

// ProfileExport è il file JSON di export (e di import).
type ProfileExport struct {
	Kind        string             `json:"kind"`
	Key         string             `json:"key"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Version     int                `json:"version"`
	ExportedAt  time.Time          `json:"exported_at"`
	Definition  profile.Definition `json:"definition"`
}

var keyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// ValidateDefinition legge e valida una definizione.
func ValidateDefinition(raw json.RawMessage) (*profile.Definition, []profile.Problem) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, []profile.Problem{{Path: "", Message: "manca la definizione"}}
	}
	if len(raw) > 256<<10 {
		return nil, []profile.Problem{{Path: "", Message: "definizione troppo grande (al massimo 256 KB)"}}
	}
	def, err := profile.Parse(raw)
	if err != nil {
		return nil, []profile.Problem{{Path: "", Message: err.Error()}}
	}
	if ps := def.Validate(); len(ps) > 0 {
		return def, ps
	}
	return def, nil
}

func profileInvalid(ps []profile.Problem) error {
	msg := "profilo non valido"
	if len(ps) > 0 {
		msg += ": " + ps[0].String()
		if len(ps) > 1 {
			msg += " (e altri " + itoa(len(ps)-1) + ")"
		}
	}
	return &Error{Status: 422, Code: "profile.invalid", Field: "definition", Msg: msg, Problems: ps}
}

func itoa(n int) string { return strconv.Itoa(n) }

func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		r = foldAccent(r)
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 60 {
		out = strings.Trim(out[:60], "-")
	}
	if out == "" {
		out = "profile"
	}
	return out
}

// profileOf porta una riga di pipeline_profiles nel profilo della configurazione.
func profileOf(r githubsql.ListProfilesRow) Profile {
	return Profile{ID: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, Preset: r.Preset, Version: int(r.CurrentVersion),
		Definition: r.Definition, UsedBy: r.UsedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// Profiles elenca i profili del tenant.
func (s *Service) Profiles(ctx context.Context, tenantID string) ([]Profile, error) {
	out := []Profile{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := githubsql.New(tx).ListProfiles(ctx)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, profileOf(r))
		}
		return nil
	})
	return out, err
}

func (s *Service) profileByID(ctx context.Context, tx pgx.Tx, id string) (*Profile, error) {
	if !validID(id) {
		return nil, ErrProfileNotFound
	}
	rows, err := githubsql.New(tx).ProfileByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrProfileNotFound
	}
	p := profileOf(githubsql.ListProfilesRow(rows[0]))
	return &p, nil
}

// GetProfile restituisce un profilo con lo storico delle versioni.
func (s *Service) GetProfile(ctx context.Context, tenantID, id string) (*Profile, []ProfileVersion, error) {
	var p *Profile
	var versions []ProfileVersion
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if p, err = s.profileByID(ctx, tx, id); err != nil {
			return err
		}
		rows, err := githubsql.New(tx).ProfileVersions(ctx, id)
		if err != nil {
			return err
		}
		for _, r := range rows {
			versions = append(versions, ProfileVersion{Version: int(r.Version), Note: r.Note, CreatedAt: r.CreatedAt, CreatedBy: r.DisplayName})
		}
		return nil
	})
	return p, versions, err
}

// GetProfileVersion restituisce la definizione di una versione.
func (s *Service) GetProfileVersion(ctx context.Context, tenantID, id string, version int) (*ProfileVersion, error) {
	if !validID(id) {
		return nil, ErrProfileNotFound
	}
	var v ProfileVersion
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		number, err := sqlval.Int32(version)
		if err != nil {
			return err
		}
		r, err := githubsql.New(tx).ProfileVersionDefinition(ctx, githubsql.ProfileVersionDefinitionParams{ProfileID: id, Version: number})
		if errors.Is(err, pgx.ErrNoRows) {
			return &Error{Status: 404, Code: "profile.version_not_found", Msg: "versione inesistente"}
		}
		v = ProfileVersion{Version: int(r.Version), Note: r.Note, CreatedAt: r.CreatedAt, CreatedBy: r.DisplayName, Def: r.Definition}
		return err
	})
	return &v, err
}

func cleanProfileMeta(in *ProfileInput) error {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		return invalid("name", "serve un nome (al massimo 120 caratteri)")
	}
	in.Description = strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(in.Description) > 2000 {
		return invalid("description", "descrizione troppo lunga")
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return invalid("note", "nota troppo lunga")
	}
	return nil
}

// CreateProfile crea un profilo (versione 1), da un preset o da una definizione.
func (s *Service) CreateProfile(ctx context.Context, a Actor, in ProfileInput) (string, error) {
	var preset *string
	if in.Preset != "" {
		p := profile.PresetByKey(in.Preset)
		if p == nil {
			return "", invalid("preset", "preset inesistente")
		}
		if len(bytes.TrimSpace(in.Definition)) == 0 {
			in.Definition = p.Definition.Canonical()
		}
		if in.Name == "" {
			in.Name = p.Name
		}
		if in.Description == "" {
			in.Description = p.Description
		}
		preset = &p.Key
	}
	if err := cleanProfileMeta(&in); err != nil {
		return "", err
	}
	def, ps := ValidateDefinition(in.Definition)
	if len(ps) > 0 {
		return "", profileInvalid(ps)
	}
	if in.Key == "" {
		in.Key = slugify(in.Name)
	}
	if !keyRe.MatchString(in.Key) {
		return "", invalid("key", "chiave non valida (minuscole, cifre e trattini)")
	}
	id := db.NewID()
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		key, err := uniqueKey(ctx, tx, in.Key)
		if err != nil {
			return err
		}
		if err := insertProfileFirst(ctx, tx, a, profileFirst{id: id, key: key, name: in.Name, description: in.Description, preset: preset, definition: def.Canonical(), note: in.Note}); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.profile.create", "pipeline_profile", id, profileCreateAudit{Key: key, Preset: in.Preset})
	})
	return id, err
}

func uniqueKey(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	cand := key
	for i := 2; i < 100; i++ {
		exists, err := githubsql.New(tx).ProfileKeyExists(ctx, cand)
		if err != nil {
			return "", err
		}
		if !exists {
			return cand, nil
		}
		suffix := "-" + itoa(i)
		base := key
		if len(base)+len(suffix) > 63 {
			base = base[:63-len(suffix)]
		}
		cand = base + suffix
	}
	return "", invalid("key", "chiave già usata")
}

// UpdateProfile modifica nome e descrizione e, se la definizione cambia, crea una nuova
// versione. Restituisce la versione corrente.
func (s *Service) UpdateProfile(ctx context.Context, a Actor, id string, in ProfileInput) (int, error) {
	if err := cleanProfileMeta(&in); err != nil {
		return 0, err
	}
	def, ps := ValidateDefinition(in.Definition)
	if len(ps) > 0 {
		return 0, profileInvalid(ps)
	}
	version := 0
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cur, err := s.profileByID(ctx, tx, id)
		if err != nil {
			return err
		}
		version, err = s.saveVersion(ctx, tx, a, cur, def, in.Note)
		if err != nil {
			return err
		}
		if err := githubsql.New(tx).UpdateProfileMeta(ctx, githubsql.UpdateProfileMetaParams{ID: id, Name: in.Name, Description: in.Description}); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.profile.update", "pipeline_profile", id, profileUpdateAudit{Version: version, NewVersion: version != cur.Version})
	})
	return version, err
}

// saveVersion aggiunge una versione se la definizione è cambiata.
func (s *Service) saveVersion(ctx context.Context, tx pgx.Tx, a Actor, cur *Profile, def *profile.Definition, note string) (int, error) {
	return saveVersionTx(ctx, tx, a, cur, def, note)
}

// saveVersionTx salva una nuova versione del profilo se la definizione è cambiata.
func saveVersionTx(ctx context.Context, tx pgx.Tx, a Actor, cur *Profile, def *profile.Definition, note string) (int, error) {
	q := githubsql.New(tx)
	canonical := def.Canonical()
	same, err := q.ProfileDefinitionUnchanged(ctx, githubsql.ProfileDefinitionUnchangedParams{ProfileID: cur.ID, Definition: canonical, Version: int32(cur.Version)})
	if err != nil {
		return 0, err
	}
	if same {
		return cur.Version, nil
	}
	next := cur.Version + 1
	if err := q.InsertProfileVersion(ctx, githubsql.InsertProfileVersionParams{ProfileID: cur.ID, Version: int32(next), Definition: canonical, Note: note,
		CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return 0, err
	}
	if err := q.SetProfileVersion(ctx, githubsql.SetProfileVersionParams{ID: cur.ID, CurrentVersion: int32(next)}); err != nil {
		return 0, err
	}
	return next, nil
}

// profileFirst è un profilo nuovo, con la sua prima versione.
type profileFirst struct {
	id, key, name, description string
	preset                     *string
	definition                 []byte
	note                       string
}

// insertProfileFirst crea il profilo e la sua versione 1.
func insertProfileFirst(ctx context.Context, tx pgx.Tx, a Actor, p profileFirst) error {
	q := githubsql.New(tx)
	if err := q.InsertProfile(ctx, githubsql.InsertProfileParams{ID: p.id, Key: p.key, Name: p.name, Description: p.description, Preset: p.preset,
		CreatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return err
	}
	return q.InsertProfileVersion(ctx, githubsql.InsertProfileVersionParams{ProfileID: p.id, Version: 1, Definition: p.definition, Note: p.note,
		CreatedBy: sqlval.OptionalString(a.MemberID)})
}

// DeleteProfile cancella un profilo non usato da nessuna integrazione.
func (s *Service) DeleteProfile(ctx context.Context, a Actor, id string) error {
	return s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cur, err := s.profileByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(cur.UsedBy) > 0 {
			return &Error{Status: 409, Code: "profile.in_use", Msg: "il profilo è usato da: " + strings.Join(cur.UsedBy, ", ")}
		}
		if err := githubsql.New(tx).DeleteProfile(ctx, id); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.profile.delete", "pipeline_profile", id, profileDeleteAudit{Key: cur.Key})
	})
}

// ExportProfile restituisce il file di export della versione corrente.
func (s *Service) ExportProfile(ctx context.Context, tenantID, id string) (*ProfileExport, error) {
	var out *ProfileExport
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		p, err := s.profileByID(ctx, tx, id)
		if err != nil {
			return err
		}
		def, err := profile.Parse(p.Definition)
		if err != nil {
			return err
		}
		out = &ProfileExport{Kind: ExportKind, Key: p.Key, Name: p.Name, Description: p.Description, Version: p.Version,
			ExportedAt: s.o.Now().UTC().Truncate(time.Second), Definition: *def}
		return nil
	})
	return out, err
}

// ImportResult dice cosa ha fatto un import.
type ImportResult struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Version int    `json:"version"`
	Created bool   `json:"created"`
}

// ImportProfile importa un file di export: un profilo con la stessa chiave riceve una
// nuova versione (se la definizione è diversa), altrimenti se ne crea uno nuovo.
func (s *Service) ImportProfile(ctx context.Context, a Actor, raw json.RawMessage) (*ImportResult, error) {
	var ex struct {
		Kind        string          `json:"kind"`
		Key         string          `json:"key"`
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Version     int             `json:"version"`
		ExportedAt  *time.Time      `json:"exported_at"`
		Definition  json.RawMessage `json:"definition"`
	}
	if err := strictjson.Unmarshal(raw, &ex); err != nil {
		return nil, invalid("document", "file non valido: serve l'export JSON di un profilo di Regia")
	}
	if ex.Kind != ExportKind {
		return nil, invalid("document", "file non valido: il campo kind deve valere "+ExportKind)
	}
	if ex.Key == "" || !keyRe.MatchString(ex.Key) {
		return nil, invalid("key", "chiave del profilo mancante o non valida")
	}
	in := ProfileInput{Key: ex.Key, Name: ex.Name, Description: ex.Description, Definition: ex.Definition, Note: "importato"}
	if err := cleanProfileMeta(&in); err != nil {
		return nil, err
	}
	def, ps := ValidateDefinition(in.Definition)
	if len(ps) > 0 {
		return nil, profileInvalid(ps)
	}
	res := &ImportResult{Key: ex.Key}
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		id, err := githubsql.New(tx).ProfileIDByKey(ctx, ex.Key)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			res.ID, res.Version, res.Created = db.NewID(), 1, true
			if err := insertProfileFirst(ctx, tx, a, profileFirst{id: res.ID, key: ex.Key, name: in.Name, description: in.Description, definition: def.Canonical(), note: in.Note}); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			cur, err := s.profileByID(ctx, tx, id)
			if err != nil {
				return err
			}
			res.ID = id
			if res.Version, err = s.saveVersion(ctx, tx, a, cur, def, in.Note); err != nil {
				return err
			}
			if err := githubsql.New(tx).UpdateProfileMeta(ctx, githubsql.UpdateProfileMetaParams{ID: id, Name: in.Name, Description: in.Description}); err != nil {
				return err
			}
		}
		return audited(ctx, tx, a, "devsecops.profile.import", "pipeline_profile", res.ID, profileImportAudit{Key: ex.Key, Version: res.Version, Created: res.Created})
	})
	return res, err
}

// definitionFor legge la definizione corrente del profilo di un'integrazione (nil se
// l'integrazione non ha profilo).
func definitionFor(ctx context.Context, tx pgx.Tx, profileID string) (*profile.Definition, int, error) {
	if profileID == "" {
		return nil, 0, nil
	}
	cur, err := githubsql.New(tx).CurrentProfileDefinition(ctx, profileID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil // profilo cancellato: si ripiega sui dati base
	}
	if err != nil {
		return nil, 0, err
	}
	def, err := profile.Parse(cur.Definition)
	if err != nil {
		return nil, 0, err
	}
	return def, int(cur.Version), nil
}
