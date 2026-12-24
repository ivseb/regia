package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"sync/atomic"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify/internal/notifysql"
	"regia/internal/platform/sqlval"
)

// Tipi di evento.
const (
	KindMention  = "mention"  // menzione in un commento
	KindComment  = "comment"  // nuovo commento su un elemento che segui
	KindRole     = "role"     // ruolo assegnato su un elemento
	KindPhase    = "phase"    // cambio di fase di un elemento che segui
	KindApproval = "approval" // passo di approvazione attivo per te, il tuo gruppo o il tuo organo
	KindReferent = "referent" // nomina a referente di team su un impatto
	// Valutazioni con questionari.
	KindReview = "review" // valutazione aperta per il tuo team, sezione assegnata, invio, esito
	KindSLA    = "sla"    // sollecito, ritardo o escalation di una valutazione
	// Avanzamento.
	KindReport = "report" // status report da scrivere (promemoria al PM) o inviato su una richiesta che segui
	// Requisiti e deroghe.
	KindRequirement = "requirement" // requisito assegnato, da verificare, verificato o respinto; deroga decisa, in scadenza, scaduta
	// Knowledge.
	KindProgram  = "program"
	KindDocument = "document" // documento controllato da rivedere, approvato o tornato in bozza
)

// Informational sono i tipi di avviso che non chiedono un'azione: finiscono nelle Attività raggruppati per
// elemento e si possono silenziare per elemento (Silence). Gli altri chiedono qualcosa a chi li riceve.
var Informational = []string{KindComment, KindRole, KindPhase}

// Kinds sono tutti i tipi, nell'ordine in cui li mostrano le preferenze.
var Kinds = []string{KindMention, KindComment, KindRole, KindPhase, KindApproval, KindReferent, KindReview, KindSLA, KindReport, KindRequirement, KindDocument, KindProgram}

// ValidKind dice se k è un tipo di evento conosciuto.
func ValidKind(k string) bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

var emailOn atomic.Bool

// EnableEmail attiva la coda delle email (outbox_events): da chiamare all'avvio solo
// se il server SMTP è configurato. Senza, le notifiche restano solo in app.
func EnableEmail(on bool) { emailOn.Store(on) }

// EmailEnabled dice se le notifiche finiscono anche nella coda delle email.
func EmailEnabled() bool { return emailOn.Load() }

// Notice è un evento da notificare. I destinatari sono l'unione di membri, membri dei
// gruppi, membri votanti degli organi e, con Followers, osservatori dell'elemento.
type Notice struct {
	Kind      string
	ElementID string
	ActorID   string // membro che ha compiuto l'azione (escluso dai destinatari)
	Members   []string
	Groups    []string
	Bodies    []string
	Followers bool
	Exclude   []string // es. i menzionati, che hanno già la loro notifica
	// NoEmail: l'avviso resta in app anche se la persona accetta le email (le regole
	// dell'organizzazione chiedono l'email una per una).
	NoEmail bool
	Payload map[string]any
}

// Emit scrive una riga di notifica per ogni destinatario e, se le email sono attive e la
// persona non le ha silenziate, un evento nell'outbox. Restituisce i destinatari.
func Emit(ctx context.Context, tx pgx.Tx, n Notice) ([]string, error) {
	return emit(ctx, tx, n, nil)
}

// EmitReferent invia al referente di un elemento i dati specifici della richiesta.
// L'identità del mittente, le preferenze e la visibilità seguono le regole comuni.
func EmitReferent(ctx context.Context, tx pgx.Tx, elementID, actorID, memberID string, payload any) ([]string, error) {
	return emit(ctx, tx, Notice{Kind: KindReferent, ElementID: elementID, ActorID: actorID, Members: []string{memberID}}, payload)
}

// EmitPayload accetta i dati specifici della notifica. Solo le fasi e le approvazioni
// autonome devono leggere o arricchire le chiavi del documento prima del salvataggio.
func EmitPayload(ctx context.Context, tx pgx.Tx, n Notice, payload any) ([]string, error) {
	if payload != nil && (n.Kind == KindPhase || n.Kind == KindApproval && n.ElementID == "") {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		n.Payload = nil
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		if err := dec.Decode(&n.Payload); err != nil {
			return nil, err
		}
		return Emit(ctx, tx, n)
	}
	return emit(ctx, tx, n, payload)
}

func emit(ctx context.Context, tx pgx.Tx, n Notice, data any) ([]string, error) {
	if n.ElementID == "" && n.Kind == KindApproval {
		return emitLooseApproval(ctx, tx, n)
	}
	if n.ElementID == "" || !ValidKind(n.Kind) {
		return nil, nil
	}
	if len(n.Members) == 0 && len(n.Groups) == 0 && len(n.Bodies) == 0 && !n.Followers {
		return nil, nil
	}
	if data == nil {
		payload := n.Payload
		if payload == nil {
			payload = map[string]any{}
		}
		if n.Kind == KindPhase {
			var err error
			if payload, err = withPhaseComment(ctx, tx, n.ElementID, payload); err != nil {
				return nil, err
			}
		}
		data = payload
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return notifysql.New(tx).EmitToRecipients(ctx, notifysql.EmitToRecipientsParams{ElementID: n.ElementID,
		Members: ids(n.Members), Groups: ids(n.Groups), Bodies: ids(n.Bodies), Followers: n.Followers,
		ActorID: sqlval.OptionalString(n.ActorID), Exclude: ids(n.Exclude), Kind: n.Kind, Payload: payload,
		EmailEnabled: EmailEnabled(), Informational: Informational, WithEmail: !n.NoEmail})
}

// ApprovalActive notifica gli assegnatari dei passi diventati attivi in una richiesta di
// approvazione (membri, gruppi, organi e i loro delegati). prevOrdinal è l'ordinale attivo
// prima dell'operazione: se non è cambiato, nessuno riceve una seconda notifica. Se il passo non ha nessuno (un comitato
// ancora vuoto) lo sa chi amministra, che può indicare chi decide o decidere d'ufficio.
func ApprovalActive(ctx context.Context, tx pgx.Tx, actorID, requestID string, prevOrdinal int) error {
	q := notifysql.New(tx)
	head, err := q.ActiveApprovalStep(ctx, requestID)
	if err == pgx.ErrNoRows || (err == nil && (head.Active == nil || int(*head.Active) <= prevOrdinal)) {
		return nil
	}
	if err != nil {
		return err
	}
	members, err := q.ActiveStepRecipients(ctx, notifysql.ActiveStepRecipientsParams{RequestID: requestID, Ordinal: *head.Active})
	if err != nil {
		return err
	}
	payload := approvalActivePayload{RequestID: requestID, Stage: head.Stage}
	if len(members) == 0 {
		payload.Event = "nobody"
		if members, err = q.ActiveAdmins(ctx); err != nil {
			return err
		}
	}
	_, err = EmitPayload(ctx, tx, Notice{Kind: KindApproval, ElementID: head.ElementID, ActorID: actorID, Members: members}, payload)
	return err
}

func ids(v []string) []string {
	out := make([]string, 0, len(v))
	for _, s := range v {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
