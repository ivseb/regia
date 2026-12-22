package testmgmt

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// SpaceInfo è uno spazio con il piano dei test.
type SpaceInfo struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Cases int    `json:"cases"`
	Write bool   `json:"write"`
}

// Spaces elenca gli spazi in cui si possono scrivere casi di test e che l'attore legge.
func (s *Service) Spaces(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]SpaceInfo, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	// Gli spazi che hanno già i casi e gli spazi di lavoro con le story (il tipo si aggiunge
	// al primo caso o alla prima cartella).
	rows, err := testsql.New(tx).ListCaseSpaces(ctx, CaseType)
	if err != nil {
		return nil, err
	}
	all := make([]SpaceInfo, len(rows))
	for i, r := range rows {
		all[i] = SpaceInfo{ID: r.ID, Key: r.Key, Name: r.Name, Cases: int(r.Cases)}
	}
	out := []SpaceInfo{}
	for _, x := range all {
		r, err := s.eng.Rights(ctx, tx, actor, x.ID)
		if err != nil {
			return nil, err
		}
		if !r.Read {
			continue
		}
		x.Write = r.Write && actor.Has(PermWrite)
		out = append(out, x)
	}
	return out, nil
}

// spaceOf risolve uno spazio per chiave o id e i diritti dell'attore.
func (s *Service) spaceOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (SpaceInfo, engine.SpaceRights, error) {
	row, err := testsql.New(tx).FindSpace(ctx, strings.TrimSpace(ref))
	x := SpaceInfo{ID: row.ID, Key: row.Key, Name: row.Name}
	if errors.Is(err, pgx.ErrNoRows) {
		return x, engine.SpaceRights{}, engine.NotFound("space", "", "spazio %q inesistente", ref)
	}
	if err != nil {
		return x, engine.SpaceRights{}, err
	}
	r, err := s.eng.Rights(ctx, tx, actor, x.ID)
	if err != nil {
		return x, r, err
	}
	if !r.Read {
		return x, r, engine.NotFound("space", "", "spazio %q inesistente", ref)
	}
	x.Write = r.Write && actor.Has(PermWrite)
	return x, r, nil
}

// ensureCaseType rende il tipo «test_case» disponibile nello spazio (solo spazi di lavoro).
func ensureCaseType(ctx context.Context, tx pgx.Tx, spaceID string) error {
	q := testsql.New(tx)
	kind, err := q.SpaceKind(ctx, spaceID)
	if err != nil {
		return err
	}
	if has, err := q.SpaceHasCaseType(ctx, testsql.SpaceHasCaseTypeParams{SpaceID: spaceID, Key: CaseType}); err != nil || has {
		return err
	}
	if kind != "project" {
		return engine.InvalidCode("validation.testing.space_kind", "space", "i casi di test stanno negli spazi di lavoro")
	}
	return q.AddCaseTypeToSpace(ctx, testsql.AddCaseTypeToSpaceParams{SpaceID: spaceID, CaseType: CaseType})
}

// Folder è una cartella del piano dei test.
type Folder struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Name     string  `json:"name"`
	Position int     `json:"position"`
	Cases    int     `json:"cases"` // casi direttamente nella cartella
}

func (s *Service) folders(ctx context.Context, tx pgx.Tx, spaceID string) ([]Folder, error) {
	rows, err := testsql.New(tx).ListFolders(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	out := make([]Folder, len(rows))
	for i, r := range rows {
		out[i] = Folder{ID: r.ID, ParentID: r.ParentID, Name: r.Name, Position: int(r.Position), Cases: int(r.Cases)}
	}
	return out, nil
}

// FolderInput crea o modifica una cartella.
type FolderInput struct {
	Space    string  `json:"space"`
	ParentID *string `json:"parent_id"`
	Name     string  `json:"name"`
	Position *int    `json:"position"`
}

func cleanFolderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", engine.Required("name", "il nome della cartella è obbligatorio")
	}
	if len(name) > maxFolderLen {
		return "", engine.TooLong("name", maxFolderLen, "nome troppo lungo")
	}
	if strings.Contains(name, "/") {
		return "", engine.InvalidCode("validation.testing.folder_name", "name", "il nome della cartella non può contenere «/»")
	}
	return name, nil
}

func folderErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return engine.InvalidCode("validation.testing.folder_exists", "name", "c'è già una cartella con questo nome qui")
	}
	return err
}

// folderSpace dice lo spazio di una cartella.
func folderSpace(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	sp, err := testsql.New(tx).FolderSpace(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.NotFound("folder", "", "cartella inesistente")
	}
	return sp, err
}

// checkParent: la cartella genitore esiste, sta nello stesso spazio e non è la cartella stessa
// né una sua discendente; la profondità resta entro il limite.
func checkParent(ctx context.Context, tx pgx.Tx, spaceID string, parent *string, self string) error {
	if parent == nil || *parent == "" {
		return nil
	}
	sp, err := folderSpace(ctx, tx, *parent)
	if err != nil {
		return err
	}
	if sp != spaceID {
		return engine.InvalidCode("validation.testing.folder_parent", "parent_id", "la cartella genitore è di un altro spazio")
	}
	anc, err := testsql.New(tx).FolderAncestry(ctx, testsql.FolderAncestryParams{ParentID: *parent, Self: self})
	if err != nil {
		return err
	}
	loop, depth := anc.IsLoop, int(anc.Depth)
	if loop {
		return engine.InvalidCode("validation.testing.folder_parent", "parent_id", "una cartella non può stare dentro sé stessa")
	}
	if depth >= maxDepth {
		return engine.InvalidCode("validation.testing.folder_depth", "parent_id", "troppi livelli di cartelle")
	}
	return nil
}

// CreateFolder crea una cartella (testing.write e scrittura sullo spazio).
func (s *Service) CreateFolder(ctx context.Context, tx pgx.Tx, actor engine.Actor, in FolderInput) (*Folder, error) {
	if err := requireReady(ctx, tx); err != nil {
		return nil, err
	}
	sp, _, err := s.spaceOf(ctx, tx, actor, in.Space)
	if err != nil {
		return nil, err
	}
	if !sp.Write {
		return nil, engine.ErrForbidden
	}
	name, err := cleanFolderName(in.Name)
	if err != nil {
		return nil, err
	}
	if in.ParentID != nil && *in.ParentID == "" {
		in.ParentID = nil
	}
	if err := checkParent(ctx, tx, sp.ID, in.ParentID, ""); err != nil {
		return nil, err
	}
	if err := ensureCaseType(ctx, tx, sp.ID); err != nil {
		return nil, err
	}
	q := testsql.New(tx)
	pos := 0
	if in.Position != nil {
		pos = *in.Position
	} else {
		n, err := q.NextFolderPosition(ctx, testsql.NextFolderPositionParams{SpaceID: sp.ID, ParentID: in.ParentID})
		if err != nil {
			return nil, err
		}
		pos = int(n)
	}
	f := Folder{ParentID: in.ParentID, Name: name, Position: pos}
	pos32, err := sqlval.Int32(pos)
	if err != nil {
		return nil, folderErr(err)
	}
	if f.ID, err = q.InsertFolder(ctx, testsql.InsertFolderParams{SpaceID: sp.ID, ParentID: in.ParentID, Name: name, Position: pos32}); err != nil {
		return nil, folderErr(err)
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.folder.create", EntityType: "test_folder", EntityID: f.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Space string `json:"space"`
		Name  string `json:"name"`
	}{sp.Key, name}); err != nil {
		return nil, err
	}
	return &f, nil
}

// UpdateFolder rinomina o sposta una cartella.
func (s *Service) UpdateFolder(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in FolderInput) (*Folder, error) {
	spID, err := folderSpace(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	sp, _, err := s.spaceOf(ctx, tx, actor, spID)
	if err != nil {
		return nil, err
	}
	if !sp.Write {
		return nil, engine.ErrForbidden
	}
	row, err := testsql.New(tx).GetFolder(ctx, id)
	if err != nil {
		return nil, err
	}
	f := Folder{ID: row.ID, ParentID: row.ParentID, Name: row.Name, Position: int(row.Position)}
	if strings.TrimSpace(in.Name) != "" {
		if f.Name, err = cleanFolderName(in.Name); err != nil {
			return nil, err
		}
	}
	if in.ParentID != nil {
		if *in.ParentID == "" {
			f.ParentID = nil
		} else {
			if err := checkParent(ctx, tx, sp.ID, in.ParentID, id); err != nil {
				return nil, err
			}
			f.ParentID = in.ParentID
		}
	}
	if in.Position != nil {
		f.Position = *in.Position
	}
	pos32, err := sqlval.Int32(f.Position)
	if err != nil {
		return nil, folderErr(err)
	}
	if err := testsql.New(tx).UpdateFolder(ctx, testsql.UpdateFolderParams{ID: id, Name: f.Name, ParentID: f.ParentID, Position: pos32}); err != nil {
		return nil, folderErr(err)
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "testing.folder.update", EntityType: "test_folder", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Name string `json:"name"`
	}{f.Name}); err != nil {
		return nil, err
	}
	return &f, nil
}

// DeleteFolder cancella una cartella vuota (niente sottocartelle né casi).
func (s *Service) DeleteFolder(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	spID, err := folderSpace(ctx, tx, id)
	if err != nil {
		return err
	}
	sp, _, err := s.spaceOf(ctx, tx, actor, spID)
	if err != nil {
		return err
	}
	if !sp.Write {
		return engine.ErrForbidden
	}
	q := testsql.New(tx)
	busy, err := q.FolderIsBusy(ctx, id)
	if err != nil {
		return err
	}
	if busy {
		return engine.InvalidCode("validation.testing.folder_not_empty", "folder", "la cartella contiene casi o sottocartelle: spostali prima")
	}
	if err := q.DeleteFolder(ctx, id); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "testing.folder.delete", EntityType: "test_folder", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}
