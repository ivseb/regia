package risk

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// auditedValue è audited con un payload tipizzato.
func auditedValue(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// riskCreated è il payload del registro alla creazione di un rischio.
type riskCreated struct {
	Matrix   string `json:"matrix"`
	Reported bool   `json:"reported"`
}

// riskChanges tiene i campi del rischio toccati da una modifica.
type riskChanges struct {
	Inherent, Residual, Category, TreatmentPlan, TreatmentDue, ReviewDue bool
	// Treatment è il nuovo trattamento (vuoto se lo toglie); nil se non cambia.
	Treatment *string
}

func (c riskChanges) none() bool { return len(c.fields()) == 0 }

// fields elenca i campi modificati in ordine alfabetico.
func (c riskChanges) fields() []string {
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

// riskAssessment è il dato scritto nella storia dell'elemento quando cambia la valutazione.
type riskAssessment struct {
	Inherent  *string `json:"inherent,omitempty"`
	Residual  *string `json:"residual,omitempty"`
	Treatment *string `json:"treatment,omitempty"`
}

// riskUpdated è il payload del registro a una modifica del rischio.
type riskUpdated struct {
	Changed []string `json:"changed"`
}

// acceptanceRequested è il payload del registro alla richiesta di accettazione.
type acceptanceRequested struct {
	Score int    `json:"score"`
	Until string `json:"until"`
}

// riskAccepted è il payload del registro all'accettazione.
type riskAccepted struct {
	Until string `json:"until"`
}

// riskNotice è il dato della notifica sul rischio: l'evento e, se serve, la data (scadenza o fine accettazione).
type riskNotice struct {
	Event string  `json:"event"`
	Until *string `json:"until,omitempty"`
}

// scoreProduct è il punteggio (probabilità per impatto) oppure nil se manca la valutazione.
func scoreProduct(l, i *int16) *int32 {
	if l == nil || i == nil {
		return nil
	}
	v := int32(*l) * int32(*i)
	return &v
}

// matrixSaved è il payload del registro al salvataggio di una matrice; Before è il «prima» completo,
// da cui si ripristina.
type matrixSaved struct {
	Key        string  `json:"key"`
	Likelihood int     `json:"likelihood"`
	Impact     int     `json:"impact"`
	Bands      int     `json:"bands"`
	Appetite   *int    `json:"appetite"`
	Before     *Matrix `json:"before,omitempty"`
}

// settingsUpdated è il payload del registro alla modifica delle impostazioni; Before è il «prima» completo.
type settingsUpdated struct {
	Columns            int       `json:"columns"`
	ContractNoticeDays int       `json:"contract_notice_days"`
	ReviewNoticeDays   int       `json:"review_notice_days"`
	Before             *Settings `json:"before"`
}

// policyUpdated è il payload del registro alla modifica della politica di accettazione.
type policyUpdated struct {
	Rules int `json:"rules"`
}

// schemeSaved è il payload del registro al salvataggio di uno schema di classificazione.
type schemeSaved struct {
	Key      string `json:"key"`
	Criteria int    `json:"criteria"`
	Stages   int    `json:"stages"`
	Active   bool   `json:"active"`
}

// entityLEI è il payload del registro per le azioni sulle entità.
type entityLEI struct {
	LEI string `json:"lei"`
}

// relationTarget e relationSource sono i dati scritti nella storia dei due estremi di una relazione.
type relationTarget struct {
	Target string `json:"target"`
}

type relationSource struct {
	Source string `json:"source"`
}
