package architecture

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/db"
)

func joinUniq(a, b string) string {
	if b == "" {
		return a
	}
	if a == "" {
		return b
	}
	for _, p := range strings.Split(a, ", ") {
		if p == b {
			return a
		}
	}
	return a + ", " + b
}

// validateC4 normalizza la specifica salvata nel layout.
func validateC4(c *C4Spec) error {
	if _, ok := c4Levels[c.Level]; !ok {
		return engine.InvalidValue("layout", "livello C4 non ammesso (context, container, component)")
	}
	c.RootID = strings.ToLower(c.RootID)
	if !uuidRe.MatchString(c.RootID) {
		return engine.InvalidValue("layout", "elemento radice del diagramma C4 non valido")
	}
	if len(c.Actors) > 30 {
		return engine.InvalidCode("validation.architecture.c4_actors_max", "layout", "al massimo 30 attori")
	}
	seen := map[string]bool{}
	for i := range c.Actors {
		a := &c.Actors[i]
		a.Name, a.Description, a.Label = strings.TrimSpace(a.Name), strings.TrimSpace(a.Description), strings.TrimSpace(a.Label)
		if a.ID == "" || len(a.ID) > 40 || seen[a.ID] || strings.ContainsAny(a.ID, " |>") {
			a.ID = db.NewID()
		}
		seen[a.ID] = true
		if a.Kind != "role" {
			a.Kind = "person"
		}
		if a.MemberID != nil && !uuidRe.MatchString(*a.MemberID) {
			return engine.InvalidValue("layout", "membro dell'attore non valido")
		}
		if a.Name == "" || len(a.Name) > 120 || len(a.Description) > 300 || len(a.Label) > 80 {
			return engine.Required("layout", "attore: nome obbligatorio (120 caratteri), descrizione 300, etichetta 80")
		}
	}
	if len(c.Hidden) > 500 {
		return engine.InvalidCode("validation.architecture.c4_hidden_too_many", "layout", "troppi nodi nascosti")
	}
	if c.Actors == nil {
		c.Actors = []C4Actor{}
	}
	return nil
}

// C4Input chiede di generare un diagramma C4 da un'applicazione o da un asset logico.
type C4Input struct {
	RootID string `json:"root_id"`
	Level  string `json:"level"`
	Name   string `json:"name"`
}

// GenerateC4 crea il diagramma del livello richiesto per l'elemento, oppure restituisce
// quello già generato (stessa radice e livello): rigenerare non duplica.
func (s *Service) GenerateC4(ctx context.Context, tx pgx.Tx, actor engine.Actor, in C4Input) (*DiagramView, bool, error) {
	if !actor.Has(PermWrite) {
		return nil, false, engine.ErrForbidden
	}
	kind, ok := c4Levels[in.Level]
	in.RootID = strings.ToLower(in.RootID)
	if !ok || !uuidRe.MatchString(in.RootID) {
		return nil, false, engine.Required("level", "serve il livello (context, container, component) e l'elemento")
	}
	existing, err := archsql.New(tx).ExistingC4Diagram(ctx, archsql.ExistingC4DiagramParams{Kind: kind, RootID: in.RootID})
	if err == nil {
		v, err := s.DiagramView(ctx, tx, actor, existing)
		return v, true, err
	}
	if err != pgx.ErrNoRows {
		return nil, false, err
	}
	g, err := loadGraph(ctx, tx, []string{in.RootID})
	if err != nil {
		return nil, false, err
	}
	if len(g.Nodes) == 0 {
		return nil, false, engine.InvalidCode("validation.architecture.c4_root_invalid", "root_id", "l'elemento non è un'applicazione o un asset logico del grafo")
	}
	root := g.Nodes[0]
	if (in.Level == "container" && root.Type == AssetType) || (in.Level == "component" && root.Type != AssetType) {
		return nil, false, engine.InvalidParams("validation.architecture.c4_level_invalid", "level", map[string]any{"type": strings.ToLower(root.TypeName)}, "questo livello non vale per %s", strings.ToLower(root.TypeName))
	}
	spec := &C4Spec{Level: in.Level, RootID: in.RootID}
	if spec.Actors, err = seedActors(ctx, tx, in.RootID); err != nil {
		return nil, false, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = map[string]string{"context": "Contesto di sistema", "container": "Container", "component": "Componenti"}[in.Level] + " · " + root.Name
	}
	if len(name) > 200 {
		name = name[:200]
	}
	layout := DiagramLayout{Nodes: []DiagramNode{}, Notes: []DiagramNote{}, C4: spec}
	v, err := s.CreateDiagram(ctx, tx, actor, DiagramInput{Name: &name, Kind: &kind, Layout: &layout})
	return v, false, err
}

// seedActors propone un attore per ruolo di stakeholder dell'elemento; senza stakeholder, un
// attore generico. Il tenant li modifica dal diagramma.
func seedActors(ctx context.Context, tx pgx.Tx, id string) ([]C4Actor, error) {
	rows, err := archsql.New(tx).StakeholderActors(ctx, id)
	if err != nil {
		return nil, err
	}
	out := []C4Actor{}
	for _, r := range rows {
		out = append(out, C4Actor{ID: db.NewID(), Name: r.Name, Kind: "role", Description: r.Who, Label: "Usa"})
	}
	if len(out) == 0 {
		out = append(out, C4Actor{ID: db.NewID(), Name: "Utente", Kind: "person", Description: "Chi usa il sistema", Label: "Usa"})
	}
	return out, nil
}
