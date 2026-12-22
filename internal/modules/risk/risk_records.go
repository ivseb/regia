package risk

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// AuditedValue è audited con un payload tipizzato.
func AuditedValue(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// RiskCreated è il payload del registro alla creazione di un rischio.
type RiskCreated struct {
	Matrix   string `json:"matrix"`
	Reported bool   `json:"reported"`
}

// RiskChanges tiene i campi del rischio toccati da una modifica.
type RiskChanges struct {
	Inherent, Residual, Category, TreatmentPlan, TreatmentDue, ReviewDue bool
	// Treatment è il nuovo trattamento (vuoto se lo toglie); nil se non cambia.
	Treatment *string
}

func (c RiskChanges) None() bool { return len(c.Fields()) == 0 }

// Fields elenca i campi modificati in ordine alfabetico.
func (c RiskChanges) Fields() []string {
	out := []string{}
	for _, f := range []struct {
		name string
		on   bool
	}{{"category", c.Category}, {"inherent", c.Inherent}, {"residual", c.Residual}, {"review_due", c.ReviewDue},
		{"treatment", c.Treatment != nil}, {"treatment_due", c.TreatmentDue}, {"treatment_plan", c.TreatmentPlan}} {
		if f.on {
			out = append(out, f.name)
		}
	}
	return out
}

// RiskAssessment è il dato scritto nella storia dell'elemento quando cambia la valutazione.
type RiskAssessment struct {
	Inherent  *string `json:"inherent,omitempty"`
	Residual  *string `json:"residual,omitempty"`
	Treatment *string `json:"treatment,omitempty"`
}

// RiskUpdated è il payload del registro a una modifica del rischio.
type RiskUpdated struct {
	Changed []string `json:"changed"`
}

// AcceptanceRequested è il payload del registro alla richiesta di accettazione.
type AcceptanceRequested struct {
	Score int    `json:"score"`
	Until string `json:"until"`
}

// RiskAccepted è il payload del registro all'accettazione.
type RiskAccepted struct {
	Until string `json:"until"`
}

// RiskNotice è il dato della notifica sul rischio: l'evento e, se serve, la data (scadenza o fine accettazione).
type RiskNotice struct {
	Event string  `json:"event"`
	Until *string `json:"until,omitempty"`
}

// ScoreProduct è il punteggio (probabilità per impatto) oppure nil se manca la valutazione.
func ScoreProduct(l, i *int16) *int32 {
	if l == nil || i == nil {
		return nil
	}
	v := int32(*l) * int32(*i)
	return &v
}

// MatrixSaved è il payload del registro al salvataggio di una matrice; Before è il «prima» completo,
// da cui si ripristina.
type MatrixSaved struct {
	Key        string  `json:"key"`
	Likelihood int     `json:"likelihood"`
	Impact     int     `json:"impact"`
	Bands      int     `json:"bands"`
	Appetite   *int    `json:"appetite"`
	Before     *Matrix `json:"before,omitempty"`
}

// SettingsUpdated è il payload del registro alla modifica delle impostazioni; Before è il «prima» completo.
type SettingsUpdated struct {
	Columns            int       `json:"columns"`
	ContractNoticeDays int       `json:"contract_notice_days"`
	ReviewNoticeDays   int       `json:"review_notice_days"`
	Before             *Settings `json:"before"`
}

// PolicyUpdated è il payload del registro alla modifica della politica di accettazione.
type PolicyUpdated struct {
	Rules int `json:"rules"`
}

// SchemeSaved è il payload del registro al salvataggio di uno schema di classificazione.
type SchemeSaved struct {
	Key      string `json:"key"`
	Criteria int    `json:"criteria"`
	Stages   int    `json:"stages"`
	Active   bool   `json:"active"`
}

// EntityLEI è il payload del registro per le azioni sulle entità.
type EntityLEI struct {
	LEI string `json:"lei"`
}

// relationTarget e relationSource sono i dati scritti nella storia dei due estremi di una relazione.
type relationTarget struct {
	Target string `json:"target"`
}

type relationSource struct {
	Source string `json:"source"`
}
