package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth/internal/authsql"
	"regia/internal/platform/rbac"
)

// Chiavi delle pipeline: "Authorization: Bearer myk_…". Una chiave appartiene a un'applicazione, non a una persona: apre
// solo gli invii di quell'applicazione (PipelineKeyAllows) e non eredita i permessi di chi l'ha creata.

// PipelineKeyPrefix apre ogni chiave di una pipeline, così si riconosce e i controlli dei segreti la trovano.
const PipelineKeyPrefix = "myk_"

const methodPipelineKey = "pipeline_key"

// NewPipelineKey crea il segreto di una chiave: si mostra una volta sola, nel database vanno l'impronta e l'inizio.
func NewPipelineKey() (secret string, hash []byte, hint string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, "", err
	}
	secret = PipelineKeyPrefix + base64.RawURLEncoding.EncodeToString(b)
	return secret, hashSecret(secret), secret[:len(PipelineKeyPrefix)+6], nil
}

// authenticatePipelineKey risolve una chiave in un Principal che può solo scrivere per la sua applicazione.
func (s *Service) authenticatePipelineKey(ctx context.Context, raw string) (*Principal, error) {
	var p *Principal
	err := s.db.Global(ctx, func(tx pgx.Tx) error {
		var err error
		if p, err = resolvePipelineKey(ctx, tx, hashSecret(raw)); err != nil {
			return err
		}
		acc, err := authsql.New(tx).AccountEmailName(ctx, p.AccountID)
		p.Email, p.DisplayName = acc.Email, acc.DisplayName
		return err
	})
	return p, err
}

func resolvePipelineKey(ctx context.Context, tx pgx.Tx, hash []byte) (*Principal, error) {
	row, err := authsql.New(tx).PipelineKeyGrant(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTokenInvalid
	}
	if err != nil {
		return nil, err
	}
	m := Membership{TenantID: row.TenantID, MemberID: row.MemberID, MemberType: row.MemberType,
		Slug: row.Slug, Name: row.Name, Status: "active"}
	return &Principal{AuthMethod: methodPipelineKey, TokenID: row.KeyID, ApplicationID: row.ApplicationID, AccountID: row.AccountID,
		TenantID: m.TenantID, MemberID: m.MemberID, MemberType: m.MemberType, Tenants: []Membership{m},
		Permissions: []string{rbac.DevsecopsGate, rbac.DevsecopsWrite}}, nil
}

// recheckPipelineKey: durante la ricezione del corpo la chiave può essere stata revocata.
func recheckPipelineKey(ctx context.Context, tx pgx.Tx, p *Principal, hash []byte) error {
	current, err := resolvePipelineKey(ctx, tx, hash)
	if err != nil {
		return err
	}
	if current.TokenID != p.TokenID || current.TenantID != p.TenantID || current.ApplicationID != p.ApplicationID {
		return ErrTokenInvalid
	}
	return nil
}

// pipelineKeyPaths sono gli unici invii che una chiave apre. Mancano di proposito quelli che riguardano più applicazioni
// insieme, come l'inventario dei servizi.
var pipelineKeyPaths = map[string]bool{
	"branches": true, "check-runs": true, "commits": true, "dependency-updates": true, "deployments": true, "external-services": true, "findings": true,
	"gate": true, "releases": true, "sboms": true, "vuln-reports": true,
}

// PipelineKeyAllows dice se una richiesta è fra quelle che una chiave può fare. Per chi non usa una chiave è sempre vero.
func (p *Principal) PipelineKeyAllows(method, path string) bool {
	if p.ApplicationID == "" {
		return true
	}
	rest, ok := strings.CutPrefix(path, "/api/v1/devsecops/")
	if !ok || method != "POST" {
		return false
	}
	if id, isStatus := strings.CutSuffix(strings.TrimPrefix(rest, "ops/requests/"), "/status"); isStatus && strings.HasPrefix(rest, "ops/requests/") {
		return id != "" && !strings.Contains(id, "/")
	}
	return pipelineKeyPaths[rest]
}
