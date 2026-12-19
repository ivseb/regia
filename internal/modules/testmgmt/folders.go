package testmgmt

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/platform/audit"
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
	rows, err := tx.Query(ctx, `select sp.id, sp.key, sp.name,
			(select count(*) from elements e join element_types ct on ct.tenant_id = e.tenant_id and ct.id = e.type_id
			 where e.tenant_id = sp.tenant_id and e.space_id = sp.id and ct.key = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.number is not null)
		from spaces sp
		where not sp.archived and ((select scope_focus()) is null or (select scope_focus()->'ids') ? sp.id::text
          or exists(select from elements e where e.space_id=sp.id and e.deleted_at is null))
        and exists (select 1 from space_types st join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
			where st.space_id = sp.id and (t.key = $1 or (t.key = 'story' and sp.kind = 'project')))
		order by sp.name, sp.key`, CaseType)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (SpaceInfo, error) {
		var x SpaceInfo
		err := r.Scan(&x.ID, &x.Key, &x.Name, &x.Cases)
		return x, err
	})
	if err != nil {
		return nil, err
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
	var x SpaceInfo
	err := tx.QueryRow(ctx, `select id, key, name from spaces where key = upper($1) or id::text = $1`, strings.TrimSpace(ref)).Scan(&x.ID, &x.Key, &x.Name)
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
	var kind string
	if err := tx.QueryRow(ctx, `select kind from spaces where id = $1`, spaceID).Scan(&kind); err != nil {
		return err
	}
	var has bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from space_types st join element_types t on t.tenant_id = st.tenant_id and t.id = st.type_id
		where st.space_id = $1 and t.key = $2)`, spaceID, CaseType).Scan(&has); err != nil || has {
		return err
	}
	if kind != "project" {
		return engine.InvalidCode("validation.testing.space_kind", "space", "i casi di test stanno negli spazi di lavoro")
	}
	_, err := tx.Exec(ctx, `insert into space_types (tenant_id, space_id, type_id) select app_tenant(), $1, id from element_types where key = $2
		on conflict do nothing`, spaceID, CaseType)
	return err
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
	rows, err := tx.Query(ctx, `select f.id, f.parent_id, f.name, f.position,
			(select count(*) from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
			 where x.folder_id = f.id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))
		from test_folders f where f.space_id = $1 order by f.position, lower(f.name)`, spaceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Folder, error) {
		var f Folder
		err := r.Scan(&f.ID, &f.ParentID, &f.Name, &f.Position, &f.Cases)
		return f, err
	})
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
	var sp string
	err := tx.QueryRow(ctx, `select space_id from test_folders where id::text = $1`, id).Scan(&sp)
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
	var loop bool
	var depth int
	err = tx.QueryRow(ctx, `with recursive up as (
			select id, parent_id, 1 as d from test_folders where id = $1
			union all select f.id, f.parent_id, up.d + 1 from test_folders f join up on f.id = up.parent_id where up.d < 50)
		select coalesce(bool_or(id::text = $2), false), coalesce(max(d), 0) from up`, *parent, self).Scan(&loop, &depth)
	if err != nil {
		return err
	}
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
	pos := 0
	if in.Position != nil {
		pos = *in.Position
	} else if err := tx.QueryRow(ctx, `select coalesce(max(position) + 1, 0) from test_folders where space_id = $1 and parent_id is not distinct from $2`,
		sp.ID, in.ParentID).Scan(&pos); err != nil {
		return nil, err
	}
	f := Folder{ParentID: in.ParentID, Name: name, Position: pos}
	if err := tx.QueryRow(ctx, `insert into test_folders (tenant_id, space_id, parent_id, name, position) values (app_tenant(), $1, $2, $3, $4) returning id`,
		sp.ID, in.ParentID, name, pos).Scan(&f.ID); err != nil {
		return nil, folderErr(err)
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.folder.create", EntityType: "test_folder", EntityID: f.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"space": sp.Key, "name": name}}); err != nil {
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
	var f Folder
	if err := tx.QueryRow(ctx, `select id, parent_id, name, position from test_folders where id = $1`, id).Scan(&f.ID, &f.ParentID, &f.Name, &f.Position); err != nil {
		return nil, err
	}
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
	if _, err := tx.Exec(ctx, `update test_folders set name = $2, parent_id = $3, position = $4, updated_at = now() where id = $1`,
		id, f.Name, f.ParentID, f.Position); err != nil {
		return nil, folderErr(err)
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "testing.folder.update", EntityType: "test_folder", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"name": f.Name}}); err != nil {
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
	var busy bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from test_folders where parent_id = $1)
		or exists (select 1 from ext_test_case x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id where x.folder_id = $1 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))`,
		id).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return engine.InvalidCode("validation.testing.folder_not_empty", "folder", "la cartella contiene casi o sottocartelle: spostali prima")
	}
	if _, err := tx.Exec(ctx, `delete from test_folders where id = $1`, id); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "testing.folder.delete", EntityType: "test_folder", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}
