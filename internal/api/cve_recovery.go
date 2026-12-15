package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

type recoveryReceipt struct {
	ID       string    `json:"id"`
	Event    string    `json:"event_id"`
	At       time.Time `json:"occurred_at"`
	Received time.Time `json:"received_at"`
	Attempts int       `json:"attempts"`
	Result   string    `json:"result_id"`
}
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
	var g gapStatus
	var saved []byte
	q := "select started_at,resumed_at,checked_at,coalesce(checked_by::text,''),coalesce(evidence,''), reconciliation from cve_interruptions where id::text=$1 and resumed_at is not null"
	if lock {
		q += " for update"
	}
	err := tx.QueryRow(ctx, q, id).Scan(&g.Started, &g.Resumed, &g.Checked, &g.CheckedBy, &g.Evidence, &saved)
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
	rows, err := tx.Query(ctx, `with sources as (
    select distinct service_id,source,kind from cve_receipts where received_at<$1 or (received_at>=$2 and occurred_at>=$1 and occurred_at<$2)
 ) select f.service_id::text,coalesce(s.name,f.service_id::text),f.source,f.kind,
 coalesce(jsonb_agg(jsonb_build_object('id',r.id,'event_id',r.event_id,'occurred_at',r.occurred_at,'received_at',r.received_at,'attempts',r.attempts,'result_id',r.result_id) order by r.event_id) filter(where r.id is not null),'[]')
 from sources f left join services s on s.id=f.service_id left join cve_receipts r on r.service_id=f.service_id and r.source=f.source and r.kind=f.kind and r.received_at>=$2 and r.occurred_at>=$1 and r.occurred_at<$2
 group by f.service_id,s.name,f.source,f.kind order by s.name,f.source,f.kind`, g.Started, g.Resumed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f sourceRecovery
		if err := rows.Scan(&f.ServiceID, &f.Name, &f.Source, &f.Kind, &f.Receipts); err != nil {
			return nil, err
		}
		g.Sources = append(g.Sources, f)
	}
	return &g, rows.Err()
}
func (s *Server) getCVEGap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) { return inspectGap(r.Context(), tx, r.PathValue("id"), false) })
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
	err := tx.QueryRow(ctx, `insert into cve_receipts(tenant_id,service_id,source,kind,event_id,occurred_at,result_id,sha256)
 values(app_tenant(),$1,$2,$3,$4,$5,$6,$7)
 on conflict (tenant_id,service_id,source,kind,event_id) do update set attempts=cve_receipts.attempts+1,last_received_at=now()
 where cve_receipts.sha256=excluded.sha256 and cve_receipts.occurred_at is not distinct from excluded.occurred_at
 returning id::text,received_at,attempts`, rc.ServiceID, m.Source, rc.Kind, m.Event, m.At, rc.ID, m.hash).Scan(&m.ID, &m.Received, &m.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidValue("event_id", "evento già ricevuto con contenuto diverso")
	}
	return &m, err
}

func (s *Server) checkCVEGap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Evidence  string             `json:"evidence"`
		Sources   []recoveryManifest `json:"sources"`
		NoSources bool               `json:"no_sources"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	note := strings.TrimSpace(in.Evidence)
	if len(note) < 5 || len(note) > 500 {
		validationProblem(w, r, "evidence", "indica il riferimento alla verifica")
		return
	}
	ctx := r.Context()
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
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
		manifests := map[recoverySource]recoveryManifest{}
		for _, m := range in.Sources {
			manifests[m.recoverySource] = m
		}
		count := 0
		for i, f := range g.Sources {
			m, ok := manifests[f.recoverySource]
			if !ok || m.Retention < 1 || m.Retention > 36500 || (m.Replay != "manual" && m.Replay != "automatic" && m.Replay != "none") || m.None != (len(m.Expected) == 0) || !m.None && m.Replay == "none" {
				return nil, engine.InvalidValue("sources", "specifica conservazione, recupero e identificativi attesi per ciascuna fonte")
			}
			have := map[string]bool{}
			for _, r := range f.Receipts {
				have[r.Event] = true
			}
			for _, event := range m.Expected {
				if !have[event] {
					return nil, engine.InvalidValue("expected", "evento mancante o ripetuto. Controlla ricevute, fonte e data di origine")
				}
				delete(have, event)
			}
			if len(have) != 0 {
				return nil, engine.InvalidValue("expected", "ricevute non previste, aggiorna il confronto")
			}
			g.Sources[i].recoveryManifest = m
			count += len(m.Expected)
		}
		if _, err := tx.Exec(ctx, `update cve_interruptions set checked_at=now(),checked_by=$2,evidence=$3,reconciliation=$4 where id::text=$1`, id, p.MemberID, note, g.Sources); err != nil {
			return nil, err
		}
		return nil, audit.Append(ctx, tx, audit.Event{Action: "tenant.cve_reconciled", EntityType: "cve_interruption", EntityID: id, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: clientIP(r), Payload: map[string]any{"evidence": note, "sources": len(g.Sources), "receipts": count}})
	})
}
func (s *Server) cveRecoveryHistory(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		rows, err := tx.Query(r.Context(), `select id::text,started_at,resumed_at,checked_at from cve_interruptions where checked_at is not null order by checked_at desc limit 25`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		type history struct {
			ID      string    `json:"id"`
			Started time.Time `json:"started_at"`
			Resumed time.Time `json:"resumed_at"`
			Checked time.Time `json:"checked_at"`
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[history])
		return map[string]any{"items": list}, err
	})
}
