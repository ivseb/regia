package servicenow

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/servicenow/internal/servicenowsql"
	"regia/internal/platform/db"
)

// Webhook in ingresso da ServiceNow (facoltativo): POST /api/v1/devsecops/servicenow/webhook/{id}.
// Lo manda una business rule (o un flow con un passo REST) quando un incidente o una change
// cambia. Il corpo è JSON e dice solo quale tabella è cambiata:
//
//	{"table": "incident", "sys_id": "…", "number": "INC0010001"}
//
// Regia non si fida del contenuto: avvia una sincronizzazione mirata di quella tabella, che
// rilegge da ServiceNow con le sue credenziali. La firma è HMAC-SHA256 del corpo con il
// segreto, in X-Regia-Signature: esadecimale (anche con il prefisso «sha256=») oppure
// base64, che è ciò che restituisce GlideCertificateEncryption.generateMac in ServiceNow.
// Senza firma, o con una firma errata, 401; senza segreto configurato, 404. Ogni consegna
// vale una volta: X-Regia-Delivery, altrimenti Idempotency-Key, altrimenti l'impronta del
// corpo.

// WebhookResult è la risposta da dare a ServiceNow.
type WebhookResult struct {
	Status  int    `json:"-"`
	Message string `json:"message"`
	Scope   string `json:"scope,omitempty"`
}

// MaxWebhookBody è il limite del corpo di un webhook.
const MaxWebhookBody = 64 << 10

// Sign calcola la firma di un corpo (esadecimale minuscolo).
func Sign(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

// VerifySignature confronta in tempo costante la firma ricevuta (esadecimale o base64) con
// quella del corpo.
func VerifySignature(secret string, body []byte, header string) bool {
	header = strings.TrimSpace(header)
	if l := strings.ToLower(header); strings.HasPrefix(l, "sha256=") {
		header = header[len("sha256="):]
	}
	if secret == "" || header == "" {
		return false
	}
	want, _ := hex.DecodeString(Sign(secret, body))
	if got, err := hex.DecodeString(header); err == nil && len(got) == len(want) {
		return hmac.Equal(got, want)
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if got, err := enc.DecodeString(header); err == nil && len(got) == len(want) {
			return hmac.Equal(got, want)
		}
	}
	return false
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
		s.o.Log.Warn("webhook ServiceNow", "error", err)
		return WebhookResult{Status: http.StatusServiceUnavailable, Message: "servizio temporaneamente non disponibile"}
	}
	if tenantID == nil {
		return notFound
	}
	delivery := strings.TrimSpace(h.Get("X-Regia-Delivery"))
	if delivery == "" {
		delivery = strings.TrimSpace(h.Get("Idempotency-Key"))
	}
	if delivery == "" {
		sum := sha256.Sum256(body)
		delivery = "body:" + hex.EncodeToString(sum[:16])
	}
	var res WebhookResult
	var scope *Scope
	err = s.o.DB.InTenant(ctx, *tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		res, scope, err = s.acceptDelivery(ctx, tx, integrationID, delivery, h, body)
		return err
	})
	if err == ErrNotFound {
		return notFound
	}
	if err != nil {
		s.o.Log.Warn("webhook ServiceNow", "error", err)
		return WebhookResult{Status: http.StatusServiceUnavailable, Message: "servizio temporaneamente non disponibile"}
	}
	if scope != nil {
		if err := s.SyncScoped(ctx, *tenantID, integrationID, *scope, background); err != nil {
			s.o.Log.Warn("webhook ServiceNow: sincronizzazione", "error", err)
		}
	}
	return res
}

// acceptDelivery verifica firma e consegna dentro la transazione e decide quale sincronizzazione
// mirata avviare (nil: nessuna); restituisce la risposta da dare a ServiceNow.
func (s *Service) acceptDelivery(ctx context.Context, tx pgx.Tx, integrationID, delivery string, h http.Header, body []byte) (WebhookResult, *Scope, error) {
	_, sec, err := s.load(ctx, tx, integrationID)
	if err != nil {
		return WebhookResult{}, nil, err
	}
	if sec.WebhookSecret == "" {
		return WebhookResult{Status: http.StatusNotFound, Message: "integrazione inesistente o senza webhook"}, nil, nil
	}
	if !VerifySignature(sec.WebhookSecret, body, h.Get("X-Regia-Signature")) {
		return WebhookResult{Status: http.StatusUnauthorized, Message: "firma mancante o non valida (X-Regia-Signature)"}, nil, nil
	}
	if len(delivery) > 100 {
		return WebhookResult{Status: http.StatusBadRequest, Message: "identificativo della consegna troppo lungo"}, nil, nil
	}
	var ev struct {
		Table string `json:"table"`
	}
	if err := json.Unmarshal(body, &ev); err != nil {
		return WebhookResult{Status: http.StatusBadRequest, Message: "corpo non valido: serve JSON con il campo table"}, nil, nil
	}
	var sc Scope
	switch strings.TrimSpace(ev.Table) {
	case "incident":
		sc.Incidents = true
	case "change_request":
		sc.Changes = true
	default:
		return WebhookResult{Status: http.StatusOK, Message: "tabella ignorata: Regia legge solo incident e change_request"}, nil, nil
	}
	fresh, err := servicenowsql.New(tx).InsertDelivery(ctx, servicenowsql.InsertDeliveryParams{IntegrationID: integrationID, DeliveryID: delivery})
	if err != nil {
		return WebhookResult{}, nil, err
	}
	if fresh == 0 {
		return WebhookResult{Status: http.StatusOK, Message: "consegna già ricevuta: ignorata"}, nil, nil
	}
	return WebhookResult{Status: http.StatusAccepted, Message: "sincronizzazione mirata avviata", Scope: sc.label()}, &sc, nil
}
