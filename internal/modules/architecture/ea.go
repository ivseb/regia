package architecture

// Architettura enterprise: capability di
// business, dipendenze tipizzate tra applicazioni, grafo con analisi d'impatto, ciclo di
// vita (TIME, fine supporto delle tecnologie), diagrammi, import ed export del catalogo.
// Questo file: tipi, provisioning, impostazioni del tenant e funzioni comuni.

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

const (
	// CapabilityType è il tipo di elemento della capability di business.
	CapabilityType = "capability"

	// RelSupports è la relazione applicazione → capability sostenuta.
	RelSupports = "supports" // applicazione → capability
	// RelRealizes è la relazione asset logico → capability realizzata.
	RelRealizes = "realizes" // asset logico → capability
	// RelCallsAPI è la dipendenza applicazione → applicazione di cui chiama le API.
	RelCallsAPI = "calls_api" // applicazione → applicazione
	// RelReadsData è la dipendenza applicazione → applicazione da cui legge dati.
	RelReadsData = "reads_data_from" // applicazione → applicazione
	// RelSendsEvts è la dipendenza applicazione → applicazione a cui manda eventi.
	RelSendsEvts = "sends_events_to" // applicazione → applicazione
	// RelUsesApp è la dipendenza applicazione → applicazione che usa.
	RelUsesApp = "uses_app" // applicazione → applicazione

	catDependency  = "dependency"
	catCapability  = "capability"
	catComposition = "composition"

	maxCapabilityDepth = 6
)

// Schema degli attributi di una dipendenza: protocollo, criticità, dati scambiati e la
// loro classificazione. I valori di "text" sono suggerimenti, quelli di "enum" vincoli.
const dependencyAttrs = `{"fields":[
 {"key":"protocol","name":"Protocollo","kind":"text","values":["REST","SOAP","gRPC","GraphQL","JDBC","SFTP","MQ","Kafka","File"]},
 {"key":"criticality","name":"Criticità","kind":"enum","values":["low","medium","high","critical"]},
 {"key":"data","name":"Dati scambiati","kind":"text"},
 {"key":"classification","name":"Classificazione dei dati","kind":"text","values":["public","internal","confidential","personal","special"]}
]}`

// eaRelationTypes sono i tipi di relazione del pacchetto di partenza. I tipi di sistema si
// possono rinominare, archiviare e adattare (schema degli attributi, tipi ammessi), non
// cancellare; altri tipi si aggiungono dalla configurazione.
var eaRelationTypes = []struct {
	key, out, in, direction, category string
	sources, targets                  []string
	attrs                             bool
}{
	{RelCallsAPI, "chiama le API di", "espone API a", "forward", catDependency, []string{AppType}, []string{AppType}, true},
	{RelReadsData, "legge dati da", "fornisce dati a", "forward", catDependency, []string{AppType}, []string{AppType}, true},
	{RelSendsEvts, "invia eventi a", "riceve eventi da", "reverse", catDependency, []string{AppType}, []string{AppType}, true},
	{RelUsesApp, "usa i servizi di", "offre servizi a", "forward", catDependency, []string{AppType}, []string{AppType}, true},
	{RelSupports, "supporta", "è supportata da", "reverse", catCapability, []string{AppType}, []string{CapabilityType}, false},
	{RelRealizes, "realizza", "è realizzata da", "reverse", catCapability, []string{AssetType}, []string{CapabilityType}, false},
}

// provisionEA configura la parte enterprise del modulo (idempotente): tipo capability con
// il suo processo, tipi di relazione, categoria dei tipi già presenti, impostazioni.
func provisionEA(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	q := archsql.New(tx)
	if err := provisionEACatalog(ctx, q); err != nil {
		return err
	}
	has, err := q.TypeHasProcess(ctx, CapabilityType)
	if err != nil || has {
		return err
	}
	raw, err := starters.ReadFile("starter/capability_standard.json")
	if err != nil {
		return err
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		return err
	}
	_, problems, err := engine.New().Import(ctx, tx, engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}, b, true)
	if err != nil {
		return errors.Join(err, errors.New(problemsText(problems)))
	}
	return nil
}

// provisionEACatalog crea il tipo capability, i tipi di relazione enterprise e le impostazioni.
func provisionEACatalog(ctx context.Context, q *archsql.Queries) error {
	typeID, err := q.ElementTypeByKey(ctx, CapabilityType)
	if errors.Is(err, pgx.ErrNoRows) {
		typeID = db.NewID()
		err = q.CreateCapabilityType(ctx, archsql.CreateCapabilityTypeParams{ID: typeID, Key: CapabilityType})
	}
	if err != nil {
		return err
	}
	if err := q.LinkSpaceType(ctx, archsql.LinkSpaceTypeParams{SpaceKey: SpaceKey, TypeID: typeID}); err != nil {
		return err
	}
	for _, r := range eaRelationTypes {
		var schema []byte
		if r.attrs {
			schema = []byte(dependencyAttrs)
		}
		if err := q.CreateEARelationType(ctx, archsql.CreateEARelationTypeParams{ID: db.NewID(), Key: r.key, OutwardName: r.out, InwardName: r.in,
			Sources: r.sources, Targets: r.targets, Schema: schema, Direction: r.direction, Category: &r.category}); err != nil {
			return err
		}
	}
	// Tipi aggiunti: la composizione degli asset e la dipendenza generica entrano nel
	// grafo. "dipende da" resta senza vincoli di tipo: serve anche, per esempio, per
	// "l'applicazione dipende dal fornitore ICT".
	if err := q.CategorizeCompositionTypes(ctx); err != nil {
		return err
	}
	if err := q.CategorizeDependencyType(ctx, []byte(dependencyAttrs)); err != nil {
		return err
	}
	return q.CreateEASettings(ctx)
}

func problemsText(ps []engine.Problem) string {
	b, _ := json.Marshal(ps)
	return string(b)
}

// ---------------------------------------------------------------------------
// Impostazioni

// Settings sono le impostazioni del catalogo: i tipi di elemento che compaiono nel grafo, il preavviso in giorni
// sulla fine del supporto delle tecnologie e il numero minimo di applicazioni sulla stessa capability per segnalare un doppione.
type Settings struct {
	NodeTypes      []string `json:"node_types"`
	EOLWarningDays int      `json:"eol_warning_days"`
	DuplicateMin   int      `json:"duplicate_min"`
}

func settings(ctx context.Context, tx pgx.Tx) (Settings, error) {
	s := Settings{NodeTypes: []string{AppType, AssetType, CapabilityType, "ict_provider"}, EOLWarningDays: 180, DuplicateMin: 2}
	row, err := archsql.New(tx).EASettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return Settings{NodeTypes: row.NodeTypes, EOLWarningDays: int(row.EolWarningDays), DuplicateMin: int(row.DuplicateMin)}, nil
}

// Settings legge le impostazioni del catalogo; senza righe salvate valgono quelle di partenza (preavviso 180 giorni, doppione da 2 applicazioni).
func (s *Service) Settings(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Settings, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	st, err := settings(ctx, tx)
	return &st, err
}

var typeKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// UpdateSettings salva le impostazioni; serve PermWrite. Da 1 a 30 tipi di elemento, preavviso tra 0 e 3650 giorni, soglia dei doppioni tra 2 e 50.
func (s *Service) UpdateSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in Settings) (*Settings, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if len(in.NodeTypes) == 0 || len(in.NodeTypes) > 30 {
		return nil, engine.Required("node_types", "indica da 1 a 30 tipi di elemento")
	}
	for _, k := range in.NodeTypes {
		if !typeKeyRe.MatchString(k) {
			return nil, engine.InvalidValue("node_types", "chiave di tipo %q non valida", k)
		}
	}
	if in.EOLWarningDays < 0 || in.EOLWarningDays > 3650 {
		return nil, engine.OutOfRange("eol_warning_days", 0, 3650, "preavviso tra 0 e 3650 giorni")
	}
	if in.DuplicateMin < 2 || in.DuplicateMin > 50 {
		return nil, engine.OutOfRange("duplicate_min", 2, 50, "soglia dei duplicati tra 2 e 50 applicazioni")
	}
	prev, err := settings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := archsql.New(tx).SaveEASettings(ctx, archsql.SaveEASettingsParams{NodeTypes: in.NodeTypes,
		EolWarningDays: int32(in.EOLWarningDays), DuplicateMin: int32(in.DuplicateMin)}); err != nil {
		return nil, err
	}
	if err := s.auditEA(ctx, tx, actor, "architecture.settings.update", "ea_settings", "", struct {
		NodeTypes []string `json:"node_types"`
		Before    Settings `json:"before"`
	}{in.NodeTypes, prev}); err != nil {
		return nil, err
	}
	return s.Settings(ctx, tx, actor)
}

// ---------------------------------------------------------------------------
// Funzioni comuni

// canRead: il grafo dell'architettura è per chi legge gli elementi (non per i richiedenti
// del portale, che citano gli asset ma non vedono l'architettura tecnica).
func canRead(actor engine.Actor) bool { return actor.Has("element.read") }

func (s *Service) auditEA(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var elementKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9]*-[0-9]+$`)

// nodeRef è un elemento del grafo risolto da un riferimento.
type nodeRef struct {
	ID, Key, Title, TypeID, TypeKey, TypeName string
}

// resolveNode trova un elemento non cancellato per id, chiave (ARC-12), codice
// dell'applicazione o della capability, oppure titolo esatto (senza distinzione di
// maiuscole) tra i tipi indicati. Più elementi con lo stesso titolo: errore.
func resolveNode(ctx context.Context, tx pgx.Tx, ref string, types []string) (*nodeRef, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, nil
	}
	q, kinds := archsql.New(tx), types
	if len(kinds) == 0 {
		kinds = nil
	}
	low := strings.ToLower(ref)
	var list []nodeRef
	var err error
	switch {
	case uuidRe.MatchString(low):
		list, err = nodeRefs(q.ResolveNodeByID(ctx, archsql.ResolveNodeByIDParams{Types: kinds, ID: low}))
	case elementKeyRe.MatchString(strings.ToUpper(ref)):
		// Precede la chiave reale. In sua assenza, SIN-01 può essere un codice
		// di catalogo: cercalo nello stesso perimetro, senza confonderlo con un titolo.
		list, err = nodeRefs(q.ResolveNodeByKey(ctx, archsql.ResolveNodeByKeyParams{Types: kinds, Ref: ref}))
		if err == nil && len(list) == 0 {
			list, err = nodeRefs(q.ResolveNodeByCode(ctx, archsql.ResolveNodeByCodeParams{Types: kinds, Code: low}))
		}
	default:
		list, err = nodeRefs(q.ResolveNodeByTitleOrCode(ctx, archsql.ResolveNodeByTitleOrCodeParams{Types: kinds, Value: low}))
	}
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	if len(list) > 1 {
		// Un codice vince sul titolo; altrimenti il riferimento è ambiguo.
		var exact []nodeRef
		for _, n := range list {
			if strings.ToLower(n.Title) != low {
				exact = append(exact, n)
			}
		}
		if len(exact) == 1 {
			return &exact[0], nil
		}
		return nil, engine.InvalidParams("validation.architecture.ref_ambiguous", "ref", map[string]any{"ref": ref}, "%q indica più elementi: usa la chiave o il codice", ref)
	}
	return &list[0], nil
}

// nodeRefs porta le righe delle quattro ricerche per riferimento allo stesso tipo.
func nodeRefs[R archsql.ResolveNodeByIDRow | archsql.ResolveNodeByKeyRow | archsql.ResolveNodeByCodeRow | archsql.ResolveNodeByTitleOrCodeRow](rows []R, err error) ([]nodeRef, error) {
	if err != nil {
		return nil, err
	}
	out := make([]nodeRef, len(rows))
	for i, r := range rows {
		n := archsql.ResolveNodeByIDRow(r)
		out[i] = nodeRef{ID: n.ID, Key: n.Ref, Title: n.Title, TypeID: n.TypeID, TypeKey: n.TypeKey, TypeName: n.TypeName}
	}
	return out, nil
}

// typeNames traduce id di tipi in chiavi.
func typeKeys(ctx context.Context, tx pgx.Tx, ids []string) ([]string, error) {
	if ids == nil {
		return nil, nil
	}
	return archsql.New(tx).TypeKeys(ctx, ids)
}
