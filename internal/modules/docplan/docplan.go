// Package docplan è il piano documentale dei progetti (docs/guide/10-documents.md, docs/development/projects.md):
// l'organizzazione dice, con righe di configurazione, quali documenti servono a un progetto secondo i suoi dati
// (dimensione, metodologia...), entro quale fase, chi li scrive e chi li approva. Quando la condizione di una riga
// diventa vera nasce un deliverable interno con la sua pagina controllata; quando torna falsa e il documento non
// era approvato, diventa «non più richiesto» (annullato con nota, mai cancellato).
//
// Il modulo non decide nulla da sé: è configurazione, non codice. Gli agganci sono:
//   - il progetto nasce (projects.Service.AfterCreate) e un campo del progetto cambia (engine.OnFieldsChanged);
//   - la pagina del documento cambia fase (engine.OnTransition): lo stato del deliverable la segue;
//   - il fatto del progetto «unapproved_required_documents» e le voci che bloccano un cancello (engine.GateItems);
//   - il cancello di fase del piano (projects.Service.DocsGate).
package docplan

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/docplan/internal/docplansql"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/platform/modules"
)

const (
	// FactMissing: documenti richiesti dal piano e non ancora approvati (o completati, se non hanno approvatore).
	FactMissing = "unapproved_required_documents"
	// FactRequired: documenti richiesti dal piano.
	FactRequired = "required_documents"

	// GateBlock è la modalità del cancello in cui un documento richiesto e non approvato blocca il passaggio di fase; è quella di partenza.
	GateBlock = "block"
	// GateWarn è la modalità del cancello in cui un documento mancante avvisa soltanto.
	GateWarn = "warn"
)

// Service è il modulo del piano documentale.
type Service struct {
	eng  *engine.Service
	kb   *knowledge.Service
	proj *projects.Service
}

// Register collega il modulo al motore e ai progetti.
func Register(eng *engine.Service, kb *knowledge.Service, proj *projects.Service) *Service {
	s := &Service{eng: eng, kb: kb, proj: proj}
	eng.Facts(projects.TypeProject, s.facts)
	eng.FactModule(projects.TypeProject, modules.Knowledge, FactMissing, FactRequired)
	eng.DescribeFacts(projects.TypeProject,
		engine.FactInfo{Key: FactRequired, Name: "Documenti richiesti dal piano documentale", Kind: "number", Example: "0"},
		engine.FactInfo{Key: FactMissing, Name: "Documenti richiesti non ancora approvati", Kind: "number", Example: "0"},
	)
	eng.OnFieldsChanged(s.onFieldsChanged)
	eng.OnTransition(s.onTransition)
	eng.GateItems(s.gateItems)
	if proj != nil {
		proj.AfterCreate = s.afterCreate
		proj.DocsGate = s.docsGate
	}
	return s
}

// sysActor agisce per conto del sistema: il piano crea pagine e deliverable anche se chi ha cambiato il dato non ha
// diritti sullo spazio dei documenti. I diritti di chi legge o decide si controllano agli endpoint.
func sysActor(a engine.Actor) engine.Actor {
	return engine.Actor{AccountID: a.AccountID, MemberID: a.MemberID, IP: a.IP, Permissions: []string{"*"}}
}

// counts: documenti richiesti e non approvati del progetto.
func counts(ctx context.Context, tx pgx.Tx, projectID string) (required, missing int, err error) {
	c, err := docplansql.New(tx).DocCounts(ctx, projectID)
	return int(c.Required), int(c.Missing), err
}

func (s *Service) facts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	req, miss, err := counts(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	f.Set(FactRequired, req)
	f.Set(FactMissing, miss)
	return nil
}

// onFieldsChanged: il dato di un progetto è cambiato; se è citato da una condizione del piano, il piano si ricalcola.
func (s *Service) onFieldsChanged(ctx context.Context, tx pgx.Tx, ev engine.FieldsChangedEvent) error {
	if ev.Element == nil || ev.Element.TypeKey != projects.TypeProject {
		return nil
	}
	rows, err := s.loadRows(ctx, tx, false)
	if err != nil || len(rows) == 0 {
		return err
	}
	for _, r := range rows {
		if r.Condition == "" {
			continue
		}
		c, err := engine.ParseCondition(r.Condition)
		if err != nil {
			continue
		}
		for _, k := range c.Keys() {
			if slices.Contains(ev.Changed, k) {
				_, err := s.Sync(ctx, tx, ev.Actor, ev.Element)
				return err
			}
		}
	}
	return nil
}

// afterCreate: il progetto è nato (da zero o da una richiesta): nascono i documenti richiesti dai suoi dati.
func (s *Service) afterCreate(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element) error {
	_, err := s.Sync(ctx, tx, actor, proj)
	return err
}

// gateItems: i documenti che bloccano un cancello del processo del progetto che conta i documenti non approvati.
func (s *Service) gateItems(ctx context.Context, tx pgx.Tx, el *engine.Element, g engine.Gate) ([]engine.GateItem, error) {
	if el.TypeKey != projects.TypeProject || !strings.Contains(g.Condition, FactMissing) {
		return nil, nil
	}
	docs, err := s.missingDocs(ctx, tx, el.ID, "")
	if err != nil {
		return nil, err
	}
	out := make([]engine.GateItem, 0, len(docs))
	for _, d := range docs {
		it := engine.GateItem{Key: d.PageKey, Title: d.Name, Who: d.WhoLine, Members: d.AuthorMembers}
		if d.PageKey != "" {
			it.Link = "/documents/" + d.PageKey
		}
		out = append(out, it)
	}
	return out, nil
}

// RolesChanged: è cambiato chi ha un ruolo sul progetto (PM, sponsor, analista…). I documenti nati quando il ruolo
// mancava ricevono ora autore e approvatori (fillRoles, dentro Sync).
func (s *Service) RolesChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error {
	full, err := s.eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return err
	}
	if full.TypeKey != projects.TypeProject {
		return nil
	}
	_, err = s.Sync(ctx, tx, actor, full)
	return err
}
