package connect

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/connectsql"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// mostKeys: per cambiare una chiave senza fermare la pipeline ne servono due, qualcuna in più per chi ha più repository.
const mostKeys = 5

// keyDays sono le durate ammesse: una chiave senza scadenza resterebbe valida anche quando nessuno se la ricorda più.
var keyDays = []int{90, 180, 365}

// PipelineKey è una chiave valida di un'applicazione, senza il segreto.
type PipelineKey struct {
	ID         string     `json:"id"`
	Hint       string     `json:"hint"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  *time.Time `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

// NewKey è una chiave appena creata: il segreto si vede solo in questa risposta.
type NewKey struct {
	ID        string    `json:"id"`
	Secret    string    `json:"secret"`
	ExpiresAt time.Time `json:"expires_at"`
}

// KeyInput chiede una chiave: per quanti giorni e per quale servizio. Il servizio serve a dire subito se quel nome è già
// di un'altra applicazione, invece di farlo scoprire al primo invio.
type KeyInput struct {
	Days    int    `json:"days"`
	Service string `json:"service"`
}

// Connection è un'applicazione vista da chi la sta collegando: che cosa arriva e con quali chiavi.
type Connection struct {
	Application ApplicationHealth `json:"application"`
	Keys        []PipelineKey     `json:"keys"`
	Now         time.Time         `json:"now"`
}

// ConnectionOf legge un'applicazione mentre la si collega.
func (s *Service) ConnectionOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Connection, error) {
	row, err := application(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	apps, err := load(ctx, tx, s.NowUTC(), connectsql.ApplicationsParams{Application: row.ID})
	if err != nil {
		return nil, err
	}
	keys, err := connectsql.New(tx).Keys(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	out := &Connection{Application: apps[0], Keys: make([]PipelineKey, len(keys)), Now: s.NowUTC()}
	out.Application.allow(actor)
	for i, k := range keys {
		out.Keys[i] = PipelineKey{ID: k.ID, Hint: k.Hint, CreatedBy: k.CreatedBy, CreatedAt: moment(k.CreatedAt), ExpiresAt: moment(k.ExpiresAt), LastUsedAt: moment(k.LastUsedAt)}
	}
	return out, nil
}

// CreatePipelineKey crea una chiave per l'applicazione.
func (s *Service) CreatePipelineKey(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in KeyInput) (*NewKey, error) {
	if in.Days == 0 {
		in.Days = keyDays[len(keyDays)-1]
	}
	if !slices.Contains(keyDays, in.Days) {
		return nil, engine.InvalidValue("days", "durata non ammessa: 90, 180 o 365 giorni")
	}
	app, err := application(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err := core.Lock(ctx, tx, "dso/key/"+app.ID); err != nil {
		return nil, err
	}
	q := connectsql.New(tx)
	if err := nameFree(ctx, q, app.ID, in.Service); err != nil {
		return nil, err
	}
	live, err := q.LiveKeys(ctx, app.ID)
	if err != nil {
		return nil, err
	}
	if live >= mostKeys {
		return nil, engine.InvalidParam("validation.devsecops.keys_limit", "", "max", mostKeys, "al massimo %d chiavi valide per applicazione: togline una che non serve più", mostKeys)
	}
	secret, hash, hint, err := auth.NewPipelineKey()
	if err != nil {
		return nil, err
	}
	key := &NewKey{ID: db.NewID(), Secret: secret, ExpiresAt: s.NowUTC().AddDate(0, 0, in.Days)}
	if err := q.KeyInsert(ctx, connectsql.KeyInsertParams{ID: key.ID, Application: app.ID, Hash: hash, Hint: hint, Member: actor.MemberID, ExpiresAt: key.ExpiresAt}); err != nil {
		return nil, err
	}
	return key, core.AuditDeployPayload(ctx, tx, actor, "devsecops.pipeline_key.create", "application", app.ID, keyAudit{Key: hint, Until: key.ExpiresAt.Format(time.DateOnly)})
}

// nameFree: il nome del servizio è libero, oppure è già di questa applicazione.
func nameFree(ctx context.Context, q *connectsql.Queries, app, name string) error {
	if name = strings.TrimSpace(name); name == "" {
		return nil
	}
	owners, err := q.ServiceOwner(ctx, name)
	if err != nil || len(owners) == 0 || owners[0] == app {
		return err
	}
	return engine.InvalidParam("validation.devsecops.key_service_taken", "service", "service", name,
		"il servizio %s esiste già e non è di questa applicazione: associalo in Regia o usa un altro nome", name)
}

// RevokePipelineKey toglie una chiave: da quel momento la pipeline che la usa non scrive più.
func (s *Service) RevokePipelineKey(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	q := connectsql.New(tx)
	row, err := q.KeyApplication(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := application(ctx, tx, actor, row.ApplicationID); err != nil {
		return err
	}
	if err := q.KeyRevoke(ctx, connectsql.KeyRevokeParams{Member: actor.MemberID, ID: id}); err != nil {
		return err
	}
	return core.AuditDeployPayload(ctx, tx, actor, "devsecops.pipeline_key.revoke", "application", row.ApplicationID, keyAudit{Key: row.Hint})
}
