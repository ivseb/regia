package teams

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// Spazi dei team: ogni team ha uno spazio di delivery (org_units.space_id) con la sua
// chiave (WEB, INT...), dove stanno epic, story, task, bug e sprint.

// TeamSpace è uno spazio di delivery con il suo team.
type TeamSpace struct {
	SpaceID      string  `json:"space_id"`
	Key          string  `json:"key"`
	Name         string  `json:"name"`
	TeamID       string  `json:"team_id"`
	Team         string  `json:"team"`
	LeadID       *string `json:"lead_id"`
	Lead         *string `json:"lead"`
	Open         int     `json:"open"`          // elementi aperti (story, task, bug)
	ActiveSprint *string `json:"active_sprint"` // chiave dello sprint attivo
	SprintTitle  *string `json:"active_sprint_title"`
	// Mine: la persona che guarda è membro del team (le pagine si aprono sul suo team, non sul primo in ordine alfabetico).
	Mine bool `json:"mine"`
}

// TeamWithoutSpace è un team che non ha ancora uno spazio di delivery.
type TeamWithoutSpace struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Proposed string `json:"proposed_key"`
}

// Spaces elenca gli spazi dei team e i team ancora senza spazio (con la chiave proposta).
func (s *Service) Spaces(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]TeamSpace, []TeamWithoutSpace, error) {
	q := timesql.New(tx)
	rows, err := q.TeamSpaces(ctx, actor.MemberID)
	if err != nil {
		return nil, nil, err
	}
	spaces := make([]TeamSpace, len(rows))
	for i, r := range rows {
		spaces[i] = TeamSpace{SpaceID: r.SpaceID, Key: r.Key, Name: r.Name, TeamID: r.TeamID, Team: r.Team, LeadID: r.LeadID, Lead: r.Lead,
			Open: int(r.Open), ActiveSprint: r.ActiveSprint, SprintTitle: r.ActiveSprintTitle, Mine: r.Mine}
	}
	teams, err := q.TeamsWithoutSpace(ctx)
	if err != nil {
		return nil, nil, err
	}
	without := make([]TeamWithoutSpace, len(teams))
	for i, t := range teams {
		without[i] = TeamWithoutSpace{ID: t.ID, Name: t.Name}
	}
	for i := range without {
		if without[i].Proposed, err = freeKey(ctx, tx, ProposeKey(without[i].Name)); err != nil {
			return nil, nil, err
		}
	}
	return spaces, without, nil
}

var spaceKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,19}$`)

// ProposeKey propone la chiave dello spazio dal nome del team: con una parola le prime tre
// lettere (Web → WEB, Integrazioni → INT), con più parole le iniziali delle parole
// significative (Dati e analisi → DA, Customer Experience → CE), senza accenti.
func ProposeKey(name string) string {
	var words []string
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		clean := strings.Map(func(r rune) rune {
			if b, ok := accents[unicode.ToLower(r)]; ok {
				r = b
			}
			if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
				return unicode.ToUpper(r)
			}
			return -1
		}, w)
		if clean == "" {
			continue
		}
		switch strings.ToLower(clean) {
		case "e", "di", "del", "della", "dei", "degli", "delle", "la", "il", "lo", "le", "gli", "and", "of", "the", "per":
			continue
		}
		words = append(words, clean)
	}
	key := ""
	switch {
	case len(words) == 0:
		key = "TEAM"
	case len(words) == 1:
		key = words[0]
		if len(key) > 3 {
			key = key[:3]
		}
	default:
		for _, w := range words {
			if len(key) < 4 {
				key += w[:1]
			}
		}
	}
	if key[0] >= '0' && key[0] <= '9' {
		key = "T" + key
	}
	return key
}

// accents: lettere accentate più comuni → lettera di base (le chiavi sono ASCII).
var accents = map[rune]rune{'à': 'a', 'á': 'a', 'â': 'a', 'ä': 'a', 'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e', 'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i',
	'ò': 'o', 'ó': 'o', 'ô': 'o', 'ö': 'o', 'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ç': 'c', 'ñ': 'n'}

// freeKey restituisce la chiave stessa o, se è già usata, la prima libera con un numero.
func freeKey(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	for i := 1; i < 100; i++ {
		cand := key
		if i > 1 {
			cand = key + strconv.Itoa(i)
		}
		// I prefissi fissi dei tipi (WP, TC, CR...) non sono chiavi di spazio (engine/keys.go).
		used := engine.ReservedSpaceKey(cand)
		if !used {
			var err error
			if used, err = timesql.New(tx).SpaceKeyUsed(ctx, cand); err != nil {
				return "", err
			}
		}
		if !used {
			return cand, nil
		}
	}
	return "", engine.InvalidParams("validation.work.space_key_exhausted", "key", map[string]any{"key": key}, "nessuna chiave libera per %s", key)
}

// SpaceInput crea lo spazio di delivery di un team.
type SpaceInput struct {
	TeamID string `json:"team_id"`
	Key    string `json:"key"`   // vuota = proposta dal nome del team
	Name   string `json:"name"`  // vuoto = nome del team
	Model  string `json:"model"` // modello di board (scrum, kanban, support) da applicare alla creazione
}

// CreateTeamSpace crea lo spazio di delivery di un team (gestori dei team o amministratori).
func (s *Service) CreateTeamSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SpaceInput) (*TeamSpace, error) {
	if !actor.Has(core.PermArch) && !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	id, err := EnsureTeamSpace(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	if in.Model != "" {
		if err := s.ApplyModelToSpace(ctx, tx, id, in.Model); err != nil {
			return nil, err
		}
	}
	list, _, err := s.Spaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].TeamID == in.TeamID {
			return &list[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// EnsureTeamSpace restituisce l'id dello spazio di delivery del team, creandolo se manca:
// chiave proposta (o indicata), tipi del work management ammessi, referente del team come
// responsabile. Si usa anche alla creazione del team e dall'azione create_epic.
func EnsureTeamSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SpaceInput) (string, error) {
	q := timesql.New(tx)
	team, err := q.LockTeam(ctx, in.TeamID)
	name, lead, spaceID := team.Name, team.ManagerID, team.SpaceID
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
	}
	if err != nil {
		return "", err
	}
	if spaceID != nil {
		return *spaceID, nil
	}
	key := strings.ToUpper(strings.TrimSpace(in.Key))
	if key == "" {
		if key, err = freeKey(ctx, tx, ProposeKey(name)); err != nil {
			return "", err
		}
	} else if !spaceKeyRe.MatchString(key) {
		return "", engine.TooLong("key", 20, "chiave non valida: lettere maiuscole e cifre, inizia con una lettera, al massimo 20 caratteri")
	} else if engine.ReservedSpaceKey(key) {
		return "", engine.InvalidParams("validation.space_key_reserved", "key", map[string]any{"key": key}, "la chiave %s è riservata alle chiavi di un tipo di elemento", key)
	} else {
		used, err := q.SpaceKeyUsed(ctx, key)
		if err != nil {
			return "", err
		}
		if used {
			return "", engine.Duplicate("key", "la chiave %s è già usata da un altro spazio", key)
		}
	}
	title := strings.TrimSpace(in.Name)
	if title == "" {
		title = name
	}
	id := db.NewID()
	if err := q.InsertTeamSpace(ctx, timesql.InsertTeamSpaceParams{ID: id, Key: key, Name: title, LeadID: lead, TeamID: in.TeamID}); err != nil {
		return "", err
	}
	if err := q.AddSpaceTypes(ctx, timesql.AddSpaceTypesParams{SpaceID: id, Keys: TypeKeys()}); err != nil {
		return "", err
	}
	if err := q.SetTeamSpace(ctx, timesql.SetTeamSpaceParams{ID: in.TeamID, SpaceID: &id}); err != nil {
		return "", err
	}
	return id, audit.AppendPayload(ctx, tx, audit.Event{Action: "space.create", EntityType: "space", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, spaceAudit{Key: key, TeamID: in.TeamID})
}
