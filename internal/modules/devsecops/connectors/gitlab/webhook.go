package gitlab

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/gitlab/internal/gitlabsql"
	"regia/internal/platform/db"
)

// Webhook in ingresso da GitLab (facoltativi): POST /api/v1/devsecops/gitlab/webhook/{id}.
// GitLab non firma il corpo: manda il segreto così com'è in X-Gitlab-Token, e Regia lo
// confronta in tempo costante; senza token o con un token errato risponde 401. La consegna
// si registra (X-Gitlab-Event-UUID, altrimenti Idempotency-Key, altrimenti l'impronta del
// corpo) per non elaborarla due volte. Gli eventi pipeline conclusa, deployment, release e
// tag push avviano una sincronizzazione mirata in background; il job periodico resta il
// meccanismo principale.

// WebhookResult è la risposta da dare a GitLab.
type WebhookResult struct {
	Status  int    `json:"-"`
	Message string `json:"message"`
	Scope   string `json:"scope,omitempty"`
}

// MaxWebhookBody è il limite del corpo di un webhook.
const MaxWebhookBody = 5 << 20

// VerifyToken confronta in tempo costante il token ricevuto con il segreto.
func VerifyToken(secret, header string) bool {
	header = strings.TrimSpace(header)
	if secret == "" || header == "" {
		return false
	}
	a, b := sha256.Sum256([]byte(secret)), sha256.Sum256([]byte(header))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// HandleWebhook verifica e smista un webhook. background: la sincronizzazione mirata parte
// in un goroutine (in produzione); falso nei test, per un esito deterministico.
func (s *Service) HandleWebhook(ctx context.Context, integrationID string, h http.Header, body []byte, background bool) WebhookResult {
	notFound := WebhookResult{Status: http.StatusNotFound, Message: "integrazione inesistente o senza webhook"}
	if !validID(integrationID) {
		return notFound
	}
	tenantID, err := s.integrationTenant(ctx, integrationID)
	if err != nil {
		s.o.Log.Warn("webhook GitLab", "error", err)
		return WebhookResult{Status: http.StatusServiceUnavailable, Message: "servizio temporaneamente non disponibile"}
	}
	if tenantID == nil {
		return notFound
	}
	event := h.Get("X-Gitlab-Event")
	delivery := strings.TrimSpace(h.Get("X-Gitlab-Event-UUID"))
	if delivery == "" {
		delivery = strings.TrimSpace(h.Get("Idempotency-Key"))
	}
	if delivery == "" {
		sum := sha256.Sum256(append([]byte(event+"\x00"), body...))
		delivery = "body:" + hex.EncodeToString(sum[:16])
	}
	var res WebhookResult
	var scope *Scope
	err = s.o.DB.InTenant(ctx, *tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		res, scope, err = s.acceptDelivery(ctx, tx, integrationID, event, delivery, h, body)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return notFound
	}
	if err != nil {
		s.o.Log.Warn("webhook GitLab", "integration", integrationID, "error", err)
		return WebhookResult{Status: http.StatusInternalServerError, Message: "errore interno"}
	}
	if scope != nil {
		if !s.isActive(ctx, *tenantID, integrationID) {
			return WebhookResult{Status: http.StatusOK, Message: "integrazione disattivata"}
		}
		if err := s.SyncScoped(ctx, *tenantID, integrationID, *scope, background); err != nil {
			s.o.Log.Warn("webhook GitLab: sincronizzazione mirata", "integration", integrationID, "error", err)
		}
	}
	return res
}

// acceptDelivery verifica token e consegna dentro la transazione e decide quale sincronizzazione
// mirata avviare (nil: nessuna); restituisce la risposta da dare a GitLab.
func (s *Service) acceptDelivery(ctx context.Context, tx pgx.Tx, integrationID, event, delivery string, h http.Header, body []byte) (WebhookResult, *Scope, error) {
	notFound := WebhookResult{Status: http.StatusNotFound, Message: "integrazione inesistente o senza webhook"}
	_, sec, err := s.load(ctx, tx, integrationID)
	if err != nil {
		return WebhookResult{}, nil, err
	}
	if sec.WebhookSecret == "" {
		return notFound, nil, nil
	}
	if !VerifyToken(sec.WebhookSecret, h.Get("X-Gitlab-Token")) {
		return WebhookResult{Status: http.StatusUnauthorized, Message: "token mancante o non valido (X-Gitlab-Token)"}, nil, nil
	}
	if len(delivery) > 100 {
		return WebhookResult{Status: http.StatusBadRequest, Message: "identificativo della consegna troppo lungo"}, nil, nil
	}
	q := gitlabsql.New(tx)
	fresh, err := q.InsertDelivery(ctx, gitlabsql.InsertDeliveryParams{IntegrationID: integrationID, DeliveryID: delivery})
	if err != nil {
		return WebhookResult{}, nil, err
	}
	if fresh == 0 {
		return WebhookResult{Status: http.StatusOK, Message: "consegna già ricevuta"}, nil, nil
	}
	if err := q.PruneDeliveries(ctx, integrationID); err != nil {
		return WebhookResult{}, nil, err
	}
	sc, msg, err := s.webhookScope(ctx, tx, integrationID, event, body)
	if err != nil {
		return WebhookResult{}, nil, err
	}
	res := WebhookResult{Status: http.StatusAccepted, Message: msg}
	if sc == nil {
		res.Status = http.StatusOK
		return res, nil, nil
	}
	res.Scope = sc.label()
	return res, sc, nil
}

func (s *Service) isActive(ctx context.Context, tenantID, id string) bool {
	var active bool
	_ = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		active, err = gitlabsql.New(tx).IntegrationIsActive(ctx, id)
		return err
	})
	return active
}

type hookPayload struct {
	ObjectKind string `json:"object_kind"`
	Status     string `json:"status"` // deployment
	Ref        string `json:"ref"`    // tag push: refs/tags/…
	ProjectID  int64  `json:"project_id"`
	Project    struct {
		ID int64 `json:"id"`
	} `json:"project"`
	Attributes struct {
		Status string `json:"status"`
		Tag    bool   `json:"tag"`
	} `json:"object_attributes"`
}

func (p hookPayload) project() int64 {
	if p.Project.ID != 0 {
		return p.Project.ID
	}
	return p.ProjectID
}

// webhookScope decide cosa sincronizzare per un evento (nil = niente).
func (s *Service) webhookScope(ctx context.Context, tx pgx.Tx, integrationID, event string, body []byte) (*Scope, string, error) {
	var p hookPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, "corpo non leggibile: ignorato", nil
	}
	kind := p.ObjectKind
	if kind == "" {
		switch event {
		case "Pipeline Hook":
			kind = "pipeline"
		case "Deployment Hook":
			kind = "deployment"
		case "Release Hook":
			kind = "release"
		case "Tag Push Hook":
			kind = "tag_push"
		}
	}
	switch kind {
	case "pipeline", "deployment", "release", "tag_push":
	default:
		return nil, "evento " + event + " ignorato", nil
	}
	if kind == "pipeline" && !isFinishedStatus(p.Attributes.Status) {
		return nil, "pipeline non ancora conclusa: ignorata", nil
	}
	if kind == "tag_push" && !strings.HasPrefix(p.Ref, "refs/tags/") {
		return nil, "push senza tag: ignorato", nil
	}
	id, err := gitlabsql.New(tx).ConfirmedProjectByExternal(ctx, gitlabsql.ConfirmedProjectByExternalParams{IntegrationID: integrationID,
		ExternalID: strconv.FormatInt(p.project(), 10)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "progetto non associato: ignorato", nil
	}
	if err != nil {
		return nil, "", err
	}
	sc := &Scope{ProjectIDs: []string{id}}
	switch kind {
	case "pipeline":
		sc.Checks = true
		if p.Attributes.Tag {
			sc.Releases = true // gli artefatti della pipeline del tag completano la Release
		}
	case "deployment":
		sc.Deployments = true
	default:
		sc.Releases = true
	}
	return sc, "sincronizzazione mirata avviata", nil
}

func isFinishedStatus(s string) bool {
	switch s {
	case "success", "failed", "canceled", "skipped":
		return true
	}
	return false
}
