package devsecops

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

type recoveryReceipt = devsecops.CVEReceipt

type recoverySource struct {
	ServiceID string `json:"service_id"`
	Source    string `json:"source"`
	Kind      string `json:"kind"`
}

type recoveryManifest struct {
	recoverySource
	Retention int      `json:"retention_days"`
	Replay    string   `json:"replay"`
	Expected  []string `json:"expected"`
	None      bool     `json:"none"`
}

type sourceRecovery struct {
	recoveryManifest
	Name     string            `json:"service"`
	Receipts []recoveryReceipt `json:"received"`
}

type gapStatus struct {
	Started   time.Time        `json:"started_at"`
	Resumed   time.Time        `json:"resumed_at"`
	Checked   *time.Time       `json:"checked_at,omitempty"`
	CheckedBy string           `json:"checked_by,omitempty"`
	Evidence  string           `json:"evidence,omitempty"`
	Sources   []sourceRecovery `json:"sources"`
}

func inspectGap(ctx context.Context, tx pgx.Tx, id string, lock bool) (*gapStatus, error) {
	head, err := devsecops.LoadCVEGap(ctx, tx, id, lock)
	g := gapStatus{Started: head.Started, Resumed: head.Resumed, Checked: head.Checked, CheckedBy: head.CheckedBy, Evidence: head.Evidence}
	saved := head.Saved
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidValue("id", "intervallo non disponibile o sospensione in corso")
	}
	if err != nil {
		return nil, err
	}
	g.Sources = []sourceRecovery{}
	if g.Checked != nil {
		if len(saved) > 0 {
			err = json.Unmarshal(saved, &g.Sources)
		}
		return &g, err
	}
	sources, err := devsecops.CVEGapSources(ctx, tx, g.Started, g.Resumed)
	if err != nil {
		return nil, err
	}
	for _, src := range sources {
		var f sourceRecovery
		f.ServiceID, f.Name, f.Source, f.Kind, f.Receipts = src.ServiceID, src.Name, src.Source, src.Kind, src.Receipts
		g.Sources = append(g.Sources, f)
	}
	return &g, nil
}

// getCVEGap restituisce un intervallo di sospensione della ricezione delle CVE già ripreso, con le fonti da
// confrontare e le ricevute arrivate dopo la ripresa; se la verifica è chiusa, il confronto salvato. Riservato
// agli amministratori.
func (s *Server) getCVEGap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) { return inspectGap(r.Context(), tx, r.PathValue("id"), false) })
}

type receiptKey struct{}

type pushReceipt struct {
	ID       string     `json:"id"`
	Event    string     `json:"event_id"`
	Source   string     `json:"source"`
	At       *time.Time `json:"occurred_at,omitempty"`
	Received time.Time  `json:"received_at"`
	Attempts int        `json:"attempts"`
	hash     string
	badTime  bool
}

// Le prove di collegamento non passano da pushJSON. Per un replay senza
// identificatore conta il corpo esatto, dopo la decompressione.
func attachReceiptMetadata(r *http.Request, raw []byte) {
	var head struct {
		Scanner string     `json:"scanner"`
		Source  string     `json:"source"`
		At      *time.Time `json:"at"`
		Scanned *time.Time `json:"scanned_at"`
	}
	_ = json.Unmarshal(raw, &head)
	meta := pushReceipt{Event: strings.TrimSpace(r.Header.Get("X-Regia-Event-ID")), Source: strings.TrimSpace(r.Header.Get("X-Regia-Source")), At: head.At, hash: fmt.Sprintf("%x", sha256.Sum256(raw))}
	if head.Scanned != nil {
		meta.At = head.Scanned
	}
	if when := strings.TrimSpace(r.Header.Get("X-Regia-Event-At")); when != "" {
		t, err := time.Parse(time.RFC3339Nano, when)
		if err != nil || (meta.At != nil && !meta.At.Equal(t)) {
			meta.badTime = true
		} else {
			meta.At = &t
		}
	}
	if meta.Source == "" {
		meta.Source = strings.TrimSpace(head.Scanner)
	}
	if meta.Source == "" {
		meta.Source = strings.TrimSpace(head.Source)
	}
	if meta.Source == "" {
		meta.Source = "pipeline"
	}
	if meta.Event == "" {
		meta.Event = meta.hash
	}
	*r = *r.WithContext(context.WithValue(r.Context(), receiptKey{}, meta))
}

func recordReceipt(ctx context.Context, tx pgx.Tx, rc *devsecops.Receipt) (*pushReceipt, error) {
	m, ok := ctx.Value(receiptKey{}).(pushReceipt)
	if !ok {
		return nil, nil
	}
	if m.badTime {
		return nil, engine.InvalidValue("event_at", "indica la data originale RFC3339 coerente con il contenuto")
	}
	if len(m.Event) > 200 || len(m.Source) > 120 || strings.ContainsAny(m.Event+m.Source, "\r\n\t") {
		return nil, engine.InvalidValue("receipt", "fonte o identificativo non valido")
	}
	var err error
	m.ID, m.Received, m.Attempts, err = devsecops.RecordCVEReceipt(ctx, tx, rc.ServiceID, m.Source, rc.Kind, m.Event, m.At, rc.ID, m.hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidValue("event_id", "evento già ricevuto con contenuto diverso")
	}
	return &m, err
}

// CheckCVEGap chiude una verifica di interruzione solo dopo il confronto delle fonti e delle ricevute e ne registra le evidenze.
func (s *Server) CheckCVEGap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Evidence  string             `json:"evidence"`
		Sources   []recoveryManifest `json:"sources"`
		NoSources bool               `json:"no_sources"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	note := strings.TrimSpace(in.Evidence)
	if len(note) < 5 || len(note) > 500 {
		shared.ValidationProblem(w, r, "evidence", "indica il riferimento alla verifica")
		return
	}
	ctx := r.Context()
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		id := r.PathValue("id")
		g, err := inspectGap(ctx, tx, id, true)
		if err != nil {
			return nil, err
		}
		if g.Checked != nil {
			return nil, engine.InvalidValue("id", "verifica già chiusa")
		}
		if (len(g.Sources) == 0) != in.NoSources || len(in.Sources) != len(g.Sources) {
			return nil, engine.InvalidValue("sources", "verifica tutte le fonti e le ricevute aggiornate")
		}
		count, err := reconcileRecoverySources(g.Sources, in.Sources)
		if err != nil {
			return nil, err
		}
		if err := devsecops.CloseCVEGap(ctx, tx, id, p.MemberID, note, g.Sources); err != nil {
			return nil, err
		}
		return nil, audit.Append(ctx, tx, audit.Event{Action: "tenant.cve_reconciled", EntityType: "cve_interruption", EntityID: id, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r), Payload: map[string]any{"evidence": note, "sources": len(g.Sources), "receipts": count}})
	})
}

func reconcileRecoverySources(sources []sourceRecovery, submitted []recoveryManifest) (int, error) {
	manifests := map[recoverySource]recoveryManifest{}
	for _, m := range submitted {
		manifests[m.recoverySource] = m
	}
	count := 0
	for i, f := range sources {
		m, ok := manifests[f.recoverySource]
		if !ok || m.Retention < 1 || m.Retention > 36500 || (m.Replay != "manual" && m.Replay != "automatic" && m.Replay != "none") || m.None != (len(m.Expected) == 0) || !m.None && m.Replay == "none" {
			return 0, engine.InvalidValue("sources", "specifica conservazione, recupero e identificativi attesi per ciascuna fonte")
		}
		have := map[string]bool{}
		for _, r := range f.Receipts {
			have[r.Event] = true
		}
		for _, event := range m.Expected {
			if !have[event] {
				return 0, engine.InvalidValue("expected", "evento mancante o ripetuto. Controlla ricevute, fonte e data di origine")
			}
			delete(have, event)
		}
		if len(have) != 0 {
			return 0, engine.InvalidValue("expected", "ricevute non previste, aggiorna il confronto")
		}
		sources[i].recoveryManifest = m
		count += len(m.Expected)
	}
	return count, nil
}

// cveRecoveryHistory elenca le ultime verifiche chiuse dopo una sospensione della ricezione delle CVE.
// Riservato agli amministratori.
func (s *Server) cveRecoveryHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		list, err := devsecops.CVEGapHistory(r.Context(), tx)
		return itemsOut{Items: list}, err
	})
}
