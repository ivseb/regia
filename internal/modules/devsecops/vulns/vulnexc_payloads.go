package vulns

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// vulnAudit scrive nel registro con un payload tipizzato: le chiavi sono quelle che il registro
// mostra, quindi i campi delle struct non si rinominano.
func vulnAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// vulnExceptionNotice è il payload delle notifiche sull'esito e sulla scadenza di un'eccezione.
type vulnExceptionNotice struct {
	Event     string `json:"event"`
	Exception string `json:"exception"`
	Until     string `json:"until,omitempty"`
}

// vulnExceptionRequestedAudit è il payload della richiesta di eccezione.
type vulnExceptionRequestedAudit struct {
	Number      int32  `json:"number"`
	Application string `json:"application"`
	Findings    int    `json:"findings"`
	Until       string `json:"until"`
	Score       int    `json:"score"`
}

// vulnExceptionDecisionAudit è il payload dell'esito di un'eccezione: l'esito c'è solo nel rifiuto,
// e lì compare anche quando è vuoto.
type vulnExceptionDecisionAudit struct {
	Number  int32   `json:"number"`
	Outcome *string `json:"outcome,omitempty"`
}

// vulnExcFinding è una vulnerabilità scelta per l'eccezione: app è vuoto per i servizi senza applicazione.
type vulnExcFinding struct {
	id, app, sev, stage string
	taken               bool
	validSecret         bool
}

func lockExceptionFindings(ctx context.Context, tx pgx.Tx, ids []string) ([]vulnExcFinding, error) {
	rows, err := vulnsql.New(tx).LockFindingsForException(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]vulnExcFinding, 0, len(rows))
	for _, r := range rows {
		out = append(out, vulnExcFinding{id: r.ID, app: sqlval.Deref(r.ApplicationElementID), sev: r.Severity, stage: r.Stage, taken: r.Taken != nil && *r.Taken, validSecret: r.ValidSecret})
	}
	return out, nil
}

// approverExists dice se l'approvatore indicato esiste: un ruolo con ambito oggetto, un organo non archiviato o una persona attiva.
func approverExists(ctx context.Context, tx pgx.Tx, a approval.Approver) (bool, error) {
	q := vulnsql.New(tx)
	switch {
	case a.Role != "":
		return q.ApproverRoleExists(ctx, a.Role)
	case a.Body != "":
		return q.ApproverBodyExists(ctx, a.Body)
	default:
		return q.ApproverMemberExists(ctx, a.Member)
	}
}

// vulnPlanStepAudit è il payload di una tappa del piano segnata come fatta o riaperta.
type vulnPlanStepAudit struct {
	Step string `json:"step"`
	Done bool   `json:"done"`
}

// vulnPlanStepLateNotice avvisa che una tappa del piano è scaduta senza essere fatta.
type vulnPlanStepLateNotice struct {
	Event     string `json:"event"`
	Exception string `json:"exception"`
	Step      int32  `json:"step"`
	Due       string `json:"due"`
}

// vulnExceptionRenewedAudit è il payload del rinnovo di un'eccezione.
type vulnExceptionRenewedAudit struct {
	Number       int32  `json:"number"`
	RenewalOf    string `json:"renewal_of"`
	RenewalCount int32  `json:"renewal_count"`
	Findings     int    `json:"findings"`
	Until        string `json:"until"`
	Class        string `json:"class"`
}

// vulnEventWindow dà limite e scostamento della storia di una vulnerabilità: senza pagina le prime sessanta voci.
func vulnEventWindow(page *core.HistoryPage) (limit, offset int64) {
	if page == nil {
		return 60, 0
	}
	page.Window("")
	return int64(page.Limit), int64(page.Offset)
}

// vulnOpenStageList sono gli stadi di «da correggere» di openStages, per le query tipizzate che li ricevono come elenco.
var vulnOpenStageList = []string{"open", "taken", "in_progress"}

// vulnSBOMAudit è il payload del registro alla ricezione di uno SBOM.
type vulnSBOMAudit struct {
	Service    string `json:"service"`
	Format     string `json:"format"`
	Components int    `json:"components"`
	SHA256     string `json:"sha256"`
}

// vulnStatementCreatedAudit è il payload della dichiarazione VEX scritta: i campi facoltativi mancano se vuoti.
type vulnStatementCreatedAudit struct {
	Number        int32  `json:"number"`
	CVE           string `json:"cve"`
	Status        string `json:"status"`
	Until         string `json:"until"`
	Applied       int    `json:"applied"`
	Package       string `json:"package,omitempty"`
	Application   string `json:"application,omitempty"`
	Justification string `json:"justification,omitempty"`
}

// vulnBulkAudit è il payload del registro per un'azione in blocco sulle vulnerabilità: la nota
// c'è solo nella riapertura, e lì compare anche quando è vuota.
type vulnBulkAudit struct {
	Count    int     `json:"count"`
	Skipped  int     `json:"skipped"`
	Reserved int     `json:"reserved,omitempty"`
	Note     *string `json:"note,omitempty"`
}

// vulnCloseNote è la nota nella storia dell'elemento chiuso (o non chiuso) da un commit con una parola chiave.
type vulnCloseNote struct {
	SHA      string `json:"sha"`
	URL      string `json:"url"`
	Keyword  string `json:"keyword"`
	Key      string `json:"key"`
	Source   string `json:"source"`
	PRNumber int    `json:"pr_number,omitempty"`
	Reason   string `json:"reason,omitempty"`
	To       string `json:"to,omitempty"`
}

// vulnLayerCounts conta le critiche e le alte di uno strato (immagine o applicazione): il valore zero manca nel JSON, come la chiave non incrementata.
type vulnLayerCounts struct {
	Critical int `json:"critical,omitempty"`
	High     int `json:"high,omitempty"`
}

// vulnReportCounts sono i conteggi salvati con un report di scansione.
type vulnReportCounts struct {
	Critical        int             `json:"critical"`
	High            int             `json:"high"`
	Medium          int             `json:"medium"`
	Low             int             `json:"low"`
	Unknown         int             `json:"unknown"`
	FixableCritical int             `json:"fixable_critical"`
	FixableHigh     int             `json:"fixable_high"`
	Image           vulnLayerCounts `json:"image"`
	App             vulnLayerCounts `json:"app"`
}

// vulnReportAudit è il payload del registro alla ricezione di un report di scansione.
type vulnReportAudit struct {
	Service  string `json:"service"`
	Scanner  string `json:"scanner"`
	Total    int    `json:"total"`
	Critical int    `json:"critical"`
	High     int    `json:"high"`
}
