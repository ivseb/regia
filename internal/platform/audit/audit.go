package audit

import (
	"context"
	"encoding/json"
	"maps"
	"net/netip"
	"reflect"

	"github.com/jackc/pgx/v5"
	"regia/internal/platform/audit/internal/auditsql"
	"regia/internal/platform/sqlval"
)

// Event è una riga del registro di controllo: chi (account e membro, con IP), che cosa (Action, come «element.update») e su quale entità. Nel payload solo identificativi, mai dati personali in chiaro.
type Event struct {
	Action     string // es. "tenant.create", "element.update"
	EntityType string
	EntityID   string // vuoto se non applicabile
	// Payload è libero: ogni azione ha i suoi campi, quindi resta una mappa (AppendPayload accetta invece
	// una struct tipizzata).
	Payload        map[string]any
	ActorAccountID string
	ActorMemberID  string
	IP             netip.Addr
}

// Append aggiunge l'evento alla catena del tenant della transazione (app.tenant_id),
// o a quella di piattaforma se la transazione non ha tenant.
// Regola GDPR: nel payload solo identificativi, mai dati personali in chiaro.
func Append(ctx context.Context, tx pgx.Tx, e Event) error {
	if e.Payload == nil {
		return AppendPayload(ctx, tx, e, struct{}{})
	}
	return AppendPayload(ctx, tx, e, e.Payload)
}

// AppendPayload registra i dati tipizzati dell'azione insieme ai metadati
// dell'evento. Il valore passato separatamente sostituisce Event.Payload.
func AppendPayload(ctx context.Context, tx pgx.Tx, e Event, value any) error {
	payload, err := eventPayload(ctx, value)
	if err != nil {
		return err
	}
	body, err := payloadJSON(payload)
	if err != nil {
		return err
	}
	arg := auditsql.AppendEventParams{Action: e.Action, EntityType: e.EntityType, EntityID: sqlval.OptionalString(e.EntityID),
		Payload: body, ActorAccount: sqlval.OptionalString(e.ActorAccountID), ActorMember: sqlval.OptionalString(e.ActorMemberID)}
	if e.IP.IsValid() {
		arg.Ip = &e.IP
	}
	return auditsql.New(tx).AppendEvent(ctx, arg)
}

// payloadJSON prepara il payload come faceva il driver per una colonna jsonb, perché la catena di hash
// firma ciò che arriva al database: un valore nullo (anche una mappa, una lista o un puntatore senza
// contenuto) resta NULL e il registro scrive un oggetto vuoto; il testo e i byte già pronti passano
// com'erano; tutto il resto con encoding/json.
func payloadJSON(v any) ([]byte, error) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Invalid:
		return nil, nil
	case reflect.Map, reflect.Pointer, reflect.Slice, reflect.Interface:
		if rv.IsNil() {
			return nil, nil
		}
	}
	switch {
	case rv.Kind() == reflect.String:
		return []byte(rv.String()), nil
	case rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8:
		return rv.Bytes(), nil
	}
	return json.Marshal(v)
}

// Le chiavi aggiunte dal contesto dipendono dalla richiesta. Solo in quel
// caso serve un oggetto modificabile. I dati del chiamante restano intatti.
func eventPayload(ctx context.Context, value any) (any, error) {
	extra, token, grant, actor := Extra(ctx), APIToken(ctx), OAuthGrant(ctx), Impersonator(ctx)
	if value == nil {
		value = struct{}{}
	}
	if len(extra) == 0 && token == "" && grant == "" && actor == "" {
		return value, nil
	}
	var payload map[string]any
	if data, ok := value.(map[string]any); ok {
		payload = maps.Clone(data)
	} else {
		// Conserva la precisione degli interi oltre i 53 bit durante l'unione.
		b, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		var fields map[string]json.RawMessage
		if err = json.Unmarshal(b, &fields); err != nil {
			return nil, err
		}
		payload = make(map[string]any, len(fields)+len(extra))
		for k, v := range fields {
			payload[k] = v
		}
	}
	if payload == nil {
		payload = make(map[string]any)
	}
	maps.Copy(payload, extra)
	if token != "" {
		payload["api_token"] = token
	}
	if grant != "" {
		payload["oauth_grant"] = grant
	}
	if actor != "" {
		payload["impersonated_by"] = actor
	}
	return payload, nil
}

// LockChain prende il lock della catena di audit del tenant (lo stesso di audit_append), fino alla
// fine della transazione. Va preso PRIMA di un lock di riga che la stessa transazione prende e poi
// tiene mentre scrive un evento (la numerazione degli spazi): una transazione che ha già scritto un
// evento e poi chiede quel lock di riga, contro una che lo tiene e aspetta l'audit, andrebbe in
// deadlock. Con un solo ordine (audit, poi riga) l'attesa è sempre in una direzione sola.
func LockChain(ctx context.Context, tx pgx.Tx) error {
	return auditsql.New(tx).LockChain(ctx)
}

type ctxKey struct{}

// WithAPIToken segna il contesto di una richiesta autenticata con un token API:
// ogni evento scritto in quel contesto riporta l'id del token nel payload.
func WithAPIToken(ctx context.Context, tokenID string) context.Context {
	return context.WithValue(ctx, ctxKey{}, tokenID)
}

type oauthKey struct{}

// WithOAuthGrant segna il contesto di una richiesta autenticata con un access token OAuth:
// ogni evento scritto in quel contesto riporta l'id del consenso nel payload.
func WithOAuthGrant(ctx context.Context, grantID string) context.Context {
	return context.WithValue(ctx, oauthKey{}, grantID)
}

type impersonatorKey struct{}

// WithImpersonator segna il contesto di una richiesta fatta simulando un'altra persona: ogni
// evento scritto in quel contesto riporta nel payload il membro che simulava. Con "" lo toglie
// (l'avvio e la fine della simulazione sono già a nome di chi amministra).
func WithImpersonator(ctx context.Context, memberID string) context.Context {
	return context.WithValue(ctx, impersonatorKey{}, memberID)
}

// Impersonator è il membro che sta simulando la persona della richiesta, vuoto altrimenti.
func Impersonator(ctx context.Context) string {
	id, _ := ctx.Value(impersonatorKey{}).(string)
	return id
}

// OAuthGrant è l'id del consenso OAuth della richiesta, vuoto altrimenti.
func OAuthGrant(ctx context.Context) string {
	id, _ := ctx.Value(oauthKey{}).(string)
	return id
}

// APIToken è l'id del token API della richiesta, vuoto per le sessioni.
func APIToken(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

type extraKey struct{}

// WithExtra aggiunge una voce al payload di ogni evento scritto in quel contesto. Serve ai
// ripristini («Torna a questa versione»): la funzione di salvataggio di sempre scrive il suo
// evento normale e questo porta in più `restored_from_seq` o `restored_from_version`, senza che
// la funzione sappia di essere chiamata da un ripristino.
func WithExtra(ctx context.Context, key string, value any) context.Context {
	old := Extra(ctx)
	m := make(map[string]any, len(old)+1)
	for k, v := range old {
		m[k] = v
	}
	m[key] = value
	return context.WithValue(ctx, extraKey{}, m)
}

// Extra sono le voci aggiunte con WithExtra.
func Extra(ctx context.Context) map[string]any {
	m, _ := ctx.Value(extraKey{}).(map[string]any)
	return m
}
