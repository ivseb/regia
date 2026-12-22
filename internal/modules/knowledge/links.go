package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Collegamenti nel grafo: una pagina «documenta» richieste, applicazioni, asset e qualunque
// altro elemento (relazione del motore), e cita elementi nel testo (kb_refs). Il dettaglio di
// quegli elementi mostra i «Documenti collegati».

// Link collega la pagina a un elemento (relazione «documenta»).
func (s *Service) Link(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string) (*PageView, error) {
	el, sp, _, err := s.loadPage(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Write {
		return nil, engine.ErrForbidden
	}
	t, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(target))
	if err != nil {
		return nil, engine.NotFound("element", "element", "elemento %q inesistente o non visibile", target)
	}
	if t.ID == el.ID {
		return nil, engine.InvalidCode("validation.knowledge.page_self_link", "element", "una pagina non documenta sé stessa")
	}
	created, err := knowledgesql.New(tx).LinkDocument(ctx, knowledgesql.LinkDocumentParams{ID: db.NewID(), RelationKey: RelDocuments,
		SourceID: el.ID, TargetID: t.ID, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if created > 0 {
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "relation", RelDocuments, struct {
			Target string `json:"target"`
		}{t.ID}, nil); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, t.ID, actor.MemberID, "relation", RelDocuments+".inverse", struct {
			Source string `json:"source"`
		}{el.ID}, nil); err != nil {
			return nil, err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.link", EntityType: TypePage, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			TargetID string `json:"target_id"`
		}{t.ID}); err != nil {
			return nil, err
		}
	}
	return s.GetPage(ctx, tx, actor, el.ID)
}

// Unlink toglie il collegamento.
func (s *Service) Unlink(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, target string) (*PageView, error) {
	el, sp, _, err := s.loadPage(ctx, tx, actor, ref, false)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Write {
		return nil, engine.ErrForbidden
	}
	removed, err := knowledgesql.New(tx).UnlinkDocument(ctx, knowledgesql.UnlinkDocumentParams{RelationKey: RelDocuments, SourceID: el.ID,
		Target: strings.TrimSpace(target)})
	if err != nil {
		return nil, err
	}
	if removed > 0 {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.unlink", EntityType: TypePage, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			Target string `json:"target"`
		}{target}); err != nil {
			return nil, err
		}
	}
	return s.GetPage(ctx, tx, actor, el.ID)
}

// ProofPoint è una revisione di un documento controllato che fa da prova, con la data e se segnala una decisione o una modifica.
type ProofPoint struct {
	Revision int       `json:"revision"`
	At       time.Time `json:"at"`
	Decision bool      `json:"decision"`
	Changed  bool      `json:"changed"`
}

// Document è una pagina collegata a un elemento: per link esplicito «documenta» o perché
// citata nel testo (Via). Per i documenti controllati porta la versione approvata e i punti di prova.
type Document struct {
	Key             string       `json:"key"`
	Title           string       `json:"title"`
	SpaceKey        string       `json:"space_key"`
	SpaceName       string       `json:"space_name"`
	State           string       `json:"state"`
	StateCategory   string       `json:"state_category"`
	Controlled      bool         `json:"controlled"`
	ApprovedVersion *int         `json:"approved_version"`
	Points          []ProofPoint `json:"points"`
	Via             string       `json:"via"` // link (documenta) | ref (citato nel testo)
	UpdatedAt       time.Time    `json:"updated_at"`
}

// Documents elenca le pagine che documentano l'elemento o lo citano, che l'attore può leggere.
func (s *Service) Documents(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Document, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	spaces, err := s.Spaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	// Le pagine sono filtrate insieme per diritto di lettura sullo spazio,
	// riservatezza e stato della bozza, anche per i collegamenti storici.
	var ids []string
	for _, sp := range spaces {
		if sp.Rights.Read {
			ids = append(ids, sp.ID)
		}
	}
	out := []Document{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := knowledgesql.New(tx).DocumentsOf(ctx, knowledgesql.DocumentsOfParams{ElementID: el.ID, RelationKey: RelDocuments, SpaceIds: ids})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		d := Document{Key: r.Key, Title: r.Title, SpaceKey: r.SpaceKey, SpaceName: r.SpaceName, State: r.State, StateCategory: r.StateCategory,
			Controlled: r.Controlled, Via: r.Via, UpdatedAt: r.UpdatedAt}
		if r.ApprovedVersion != nil {
			approved := int(*r.ApprovedVersion)
			d.ApprovedVersion = &approved
		}
		if err := json.Unmarshal(r.Points, &d.Points); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// RefInfo descrive un elemento citato in una pagina, per mostrarne lo stato accanto alla chiave.
type RefInfo struct {
	Key           string `json:"key"`
	Title         string `json:"title"`
	Type          string `json:"type"`
	TypeName      string `json:"type_name"`
	State         string `json:"state"`
	StateCategory string `json:"state_category"`
}

// Refs restituisce titolo e stato degli elementi citati che l'attore può leggere (massimo 200).
func (s *Service) Refs(ctx context.Context, tx pgx.Tx, actor engine.Actor, keys []string) ([]RefInfo, error) {
	out := []RefInfo{}
	seen := map[string]bool{}
	for _, k := range keys {
		k = strings.ToUpper(strings.TrimSpace(k))
		if k == "" || seen[k] || !keyRe.MatchString(k) || len(seen) >= 200 {
			continue
		}
		seen[k] = true
		el, err := s.eng.Get(ctx, tx, actor, k)
		if errors.Is(err, engine.ErrNotFound) {
			continue // inesistente o non visibile: resta testo semplice
		}
		if err != nil {
			return nil, err
		}
		// Key è la chiave citata nel testo, anche una di prima della numerazione per tipo (alias):
		// il client la abbina al testo, il link porta comunque all'elemento.
		out = append(out, RefInfo{Key: k, Title: el.Title, Type: el.TypeKey, TypeName: el.TypeName, State: el.State, StateCategory: el.StateCategory})
	}
	return out, nil
}
