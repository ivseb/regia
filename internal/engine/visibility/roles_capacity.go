package visibility

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/visibilitysql"
)

// Capacità dei ruoli sugli elementi (roles.capabilities).
//
// Il codice non guarda più la chiave fissa di un ruolo («project_manager», «pmo»…): ogni ruolo dichiara
// che cosa può fare e il codice guarda la capacità. Un'organizzazione che chiama diversamente i suoi ruoli,
// o ne aggiunge, ottiene gli stessi poteri dichiarandoli. I predefiniti (DefaultRoleCaps) riproducono il
// comportamento di quando le chiavi erano fisse.

// Nomi delle capacità, come stanno nel JSON.
const (
	CapPlans            = "plans"             // pianifica il progetto
	CapSingle           = "single"            // un solo titolare per elemento
	CapCreatesProject   = "creates_project"   // crea il progetto dalla richiesta
	CapManagesDocuments = "manages_documents" // gestisce il piano documentale
	CapEditsDemand      = "edits_demand"      // modifica i dati della domanda
	CapVerifiesEstimate = "verifies_estimate" // conferma la stima di una richiesta
	CapPlansPart        = "plans_part"        // pianifica la sua parte del progetto (il work package su cui ha il ruolo)
)

// Caps elenca le capacità booleane, nell'ordine in cui l'interfaccia le mostra.
var Caps = []string{CapPlans, CapPlansPart, CapSingle, CapCreatesProject, CapManagesDocuments, CapEditsDemand, CapVerifiesEstimate}

// RoleCaps è ciò che un ruolo dichiara di poter fare. Tutto è facoltativo.
type RoleCaps struct {
	Plans            bool `json:"plans,omitempty"`
	Single           bool `json:"single,omitempty"`
	CreatesProject   bool `json:"creates_project,omitempty"`
	ManagesDocuments bool `json:"manages_documents,omitempty"`
	EditsDemand      bool `json:"edits_demand,omitempty"`
	VerifiesEstimate bool `json:"verifies_estimate,omitempty"`
	PlansPart        bool `json:"plans_part,omitempty"`
	// AppointedBy: chi può assegnare il ruolo su un elemento. Voci: la chiave di un ruolo,
	// «body:<tipo organo>», «team_lead» (il responsabile del team dell'elemento) o «admin».
	// Vuoto: vale la regola di sempre (chi può modificare i ruoli dell'elemento).
	AppointedBy []string `json:"appointed_by,omitempty"`
	// AppointBy: in quale fase si nomina il ruolo (significato di fase o nome di fase). Per ora solo
	// salvato e mostrato, nessun blocco.
	AppointBy string `json:"appoint_by,omitempty"`
}

// Has dice se il ruolo ha la capacità indicata (una delle costanti Cap…).
func (c RoleCaps) Has(capability string) bool {
	switch capability {
	case CapPlans:
		return c.Plans
	case CapSingle:
		return c.Single
	case CapCreatesProject:
		return c.CreatesProject
	case CapManagesDocuments:
		return c.ManagesDocuments
	case CapEditsDemand:
		return c.EditsDemand
	case CapVerifiesEstimate:
		return c.VerifiesEstimate
	case CapPlansPart:
		return c.PlansPart
	}
	return false
}

// DefaultRoleCaps: le capacità dei ruoli di partenza, per chiave. Sono ciò che il codice faceva con le chiavi
// fisse; la migrazione 0402 li scrive sui ruoli esistenti e RoleCapsOf li usa come ripiego quando la colonna
// è vuota e la chiave è una di queste.
var DefaultRoleCaps = map[string]RoleCaps{
	"project_manager": {Plans: true, Single: true, CreatesProject: true, ManagesDocuments: true},
	"pmo":             {Plans: true, CreatesProject: true, ManagesDocuments: true, EditsDemand: true},
	"demand_manager":  {CreatesProject: true, EditsDemand: true},
	// Chi conosce il lavoro dalla parte dell'informatica: la stima scritta da chi chiede la legge e la conferma lui.
	"it_contact":      {VerifiesEstimate: true},
	"sponsor":         {Single: true},
	"business_owner":  {Single: true},
	"program_manager": {Single: true},
	// Il PM d'area: più persone sullo stesso progetto, ciascuna sul suo work package; lo nomina il
	// referente del team del work package.
	"area_pm": {PlansPart: true, AppointedBy: []string{"team_lead"}},
	// Il referente del team pianifica la parte affidata al suo team, anche senza nominare un PM d'area.
	"team_lead": {PlansPart: true},
}

// DefaultCapsOf restituisce le capacità predefinite di una chiave e se la chiave è tra quelle note.
func DefaultCapsOf(key string) (RoleCaps, bool) {
	c, ok := DefaultRoleCaps[key]
	return c, ok
}

// DefaultCapsJSON è il JSON da scrivere su un ruolo di partenza appena creato: i predefiniti della chiave, o «{}»
// per una chiave che non è tra quelle note.
func DefaultCapsJSON(key string) []byte {
	if c, ok := DefaultCapsOf(key); ok {
		return MarshalRoleCaps(c)
	}
	return []byte("{}")
}

// ParseRoleCaps legge il JSON della colonna. Il JSON vuoto («{}» o assente) restituisce vuoto = false.
func ParseRoleCaps(raw []byte) (RoleCaps, bool) {
	var c RoleCaps
	if len(raw) == 0 || json.Unmarshal(raw, &c) != nil {
		return RoleCaps{}, false
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || len(m) == 0 {
		return RoleCaps{}, false
	}
	return c, true
}

// MarshalRoleCaps scrive il JSON da salvare: sempre le caselle esplicite (anche false), così un ruolo
// a cui l'amministratore ha tolto tutto non torna ai predefiniti.
func MarshalRoleCaps(c RoleCaps) []byte {
	by := c.AppointedBy
	if by == nil {
		by = []string{}
	}
	b, _ := json.Marshal(map[string]any{
		CapPlans: c.Plans, CapSingle: c.Single, CapCreatesProject: c.CreatesProject,
		CapManagesDocuments: c.ManagesDocuments, CapEditsDemand: c.EditsDemand, CapPlansPart: c.PlansPart,
		CapVerifiesEstimate: c.VerifiesEstimate,
		"appointed_by":      by, "appoint_by": c.AppointBy,
	})
	return b
}

// RoleCapsOf legge le capacità di tutti i ruoli dell'organizzazione, per chiave: l'unico punto di lettura.
func RoleCapsOf(ctx context.Context, tx pgx.Tx) (map[string]RoleCaps, error) {
	rows, err := visibilitysql.New(tx).RoleCapabilities(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]RoleCaps, len(rows))
	for _, row := range rows {
		// La query esclude le chiavi nulle ma la colonna è facoltativa.
		key := *row.Key
		c, declared := ParseRoleCaps(row.Capabilities)
		if !declared {
			c, _ = DefaultCapsOf(key)
		}
		out[key] = c
	}
	return out, nil
}

// RolesWith elenca le chiavi dei ruoli che hanno la capacità, in ordine alfabetico.
func RolesWith(ctx context.Context, tx pgx.Tx, capability string) ([]string, error) {
	caps, err := RoleCapsOf(ctx, tx)
	if err != nil {
		return nil, err
	}
	return rolesWith(caps, capability), nil
}

func rolesWith(caps map[string]RoleCaps, capability string) []string {
	out := []string{}
	for k, c := range caps {
		if c.Has(capability) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// HasRoleWith dice se il membro ha sull'elemento un ruolo con la capacità (di persona o per gruppo).
func HasRoleWith(ctx context.Context, tx pgx.Tx, elementID, memberID, capability string) (bool, error) {
	if memberID == "" {
		return false, nil
	}
	roles, err := RolesWith(ctx, tx, capability)
	if err != nil || len(roles) == 0 {
		return false, err
	}
	return HasRole(ctx, tx, elementID, memberID, roles)
}
