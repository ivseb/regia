// Package audit scrive eventi nel registro a prova di manomissione.
// La catena di hash è calcolata nel database (funzione audit_append), dentro la
// stessa transazione della modifica: o si salvano entrambe o nessuna.
package audit

import (
	"context"
	"net/netip"

	"github.com/jackc/pgx/v5"
)

type Event struct {
	Action         string // es. "tenant.create", "element.update"
	EntityType     string
	EntityID       string // vuoto se non applicabile
	Payload        map[string]any
	ActorAccountID string
	ActorMemberID  string
	IP             netip.Addr
}

// Append aggiunge l'evento alla catena del tenant della transazione (app.tenant_id),
// o a quella di piattaforma se la transazione non ha tenant.
// Regola GDPR: nel payload solo identificativi, mai dati personali in chiaro.
func Append(ctx context.Context, tx pgx.Tx, e Event) error {
	var ip any
	if e.IP.IsValid() {
		ip = e.IP.String()
	}
	payload := e.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	if extra := Extra(ctx); len(extra) > 0 {
		// Ripristino: l'evento dice da quale evento (o versione) è partito.
		p := make(map[string]any, len(payload)+len(extra))
		for k, v := range payload {
			p[k] = v
		}
		for k, v := range extra {
			p[k] = v
		}
		payload = p
	}
	if id := APIToken(ctx); id != "" {
		// Richiesta fatta con un token API: l'evento dice quale (copia, la mappa è del chiamante).
		p := make(map[string]any, len(payload)+1)
		for k, v := range payload {
			p[k] = v
		}
		p["api_token"] = id
		payload = p
	}
	if id := OAuthGrant(ctx); id != "" {
		// Richiesta fatta con un access token OAuth (server MCP): l'evento dice di quale consenso.
		p := make(map[string]any, len(payload)+1)
		for k, v := range payload {
			p[k] = v
		}
		p["oauth_grant"] = id
		payload = p
	}
	if id := Impersonator(ctx); id != "" {
		// Richiesta fatta da un amministratore che simula la persona (auth/impersonate.go): l'evento
		// resta a nome della persona simulata e dice chi c'era davvero (l'id del membro).
		p := make(map[string]any, len(payload)+1)
		for k, v := range payload {
			p[k] = v
		}
		p["impersonated_by"] = id
		payload = p
	}
	_, err := tx.Exec(ctx, "select audit_append($1, $2, $3, $4, $5, $6, $7)",
		e.Action, e.EntityType, nullable(e.EntityID), payload, nullable(e.ActorAccountID), nullable(e.ActorMemberID), ip)
	return err
}

// LockChain prende il lock della catena di audit del tenant (lo stesso di audit_append), fino alla
// fine della transazione. Va preso PRIMA di un lock di riga che la stessa transazione prende e poi
// tiene mentre scrive un evento (la numerazione degli spazi): una transazione che ha già scritto un
// evento e poi chiede quel lock di riga, contro una che lo tiene e aspetta l'audit, andrebbe in
// deadlock. Con un solo ordine (audit, poi riga) l'attesa è sempre in una direzione sola.
func LockChain(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended('mytrack.audit:' || coalesce(app_tenant()::text, 'platform'), 0))")
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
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
