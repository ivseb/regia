package devsecops

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
)

// Rilievi inseriti a mano: quello che uno scanner non trova. Un penetration test, un audit, una
// segnalazione arrivano come documento; chi fa sicurezza li registra qui e da quel momento
// seguono lo stesso percorso delle altre vulnerabilità (scadenza dalla politica, team
// dell'applicazione, presa in carico, eccezione, chiusura). Non hanno un servizio né una
// versione: nessuna analisi li chiude da soli, si chiudono a mano.

// manualSourcePrefix distingue i rilievi a mano nella colonna source dei finding.
const manualSourcePrefix = "manual:"

var manualKinds = []string{"pentest", "audit", "other"}

// ManualFindingInput è il rilievo da registrare.
type ManualFindingInput struct {
	// Application: codice, riferimento (APP-12) o id dell'applicazione del catalogo.
	Application string `json:"application"`
	// Kind: pentest, audit, other.
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Severity string `json:"severity"`
	// Reference: l'identificativo del rilievo nel rapporto (PT-2026-07). Vuoto: lo dà Regia.
	Reference   string `json:"reference"`
	Description string `json:"description"`
	// Reporter: chi lo ha trovato (la società del test, l'auditor).
	Reporter string `json:"reporter"`
	URL      string `json:"url"`
	// FoundAt: quando è stato trovato (AAAA-MM-GG); da lì parte la scadenza. Vuoto: oggi.
	FoundAt string `json:"found_at"`
}

// ManualInfo è la parte di un rilievo a mano che le vulnerabilità degli scanner non hanno.
type ManualInfo struct {
	Kind        string `json:"kind"`
	Description string `json:"description"`
	Reporter    string `json:"reporter"`
	CreatedBy   string `json:"created_by"`
}

func (in *ManualFindingInput) clean(now time.Time) (time.Time, error) {
	in.Application = strings.TrimSpace(in.Application)
	in.Kind = strings.TrimSpace(in.Kind)
	in.Title = clip(strings.TrimSpace(in.Title), 200)
	in.Severity = strings.TrimSpace(in.Severity)
	in.Reference = clip(strings.ToUpper(strings.TrimSpace(in.Reference)), 60)
	in.Description = clip(strings.TrimSpace(in.Description), 4000)
	in.Reporter = clip(strings.TrimSpace(in.Reporter), 200)
	in.URL = strings.TrimSpace(in.URL)
	in.FoundAt = strings.TrimSpace(in.FoundAt)
	if in.Application == "" {
		return now, engine.Required("application", "scegli l'applicazione a cui si riferisce il rilievo")
	}
	if in.Title == "" {
		return now, engine.Required("title", "scrivi che cosa è stato trovato")
	}
	if !slices.Contains(manualKinds, in.Kind) {
		return now, engine.InvalidValue("kind", "il tipo è pentest, audit oppure other")
	}
	if !slices.Contains([]string{"low", "medium", "high", "critical"}, in.Severity) {
		return now, engine.InvalidValue("severity", "la gravità è low, medium, high oppure critical")
	}
	if in.URL != "" {
		u, err := url.Parse(in.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return now, engine.InvalidValue("url", "il collegamento deve cominciare con http:// o https://")
		}
	}
	found := now
	if in.FoundAt != "" {
		day, err := time.ParseInLocation("2006-01-02", in.FoundAt, now.Location())
		if err != nil {
			return now, engine.InvalidValue("found_at", "la data è nel formato AAAA-MM-GG")
		}
		if day.After(now) {
			return now, engine.InvalidCode("validation.devsecops.manual_future", "found_at", "la data del rilievo non può essere nel futuro")
		}
		found = day
	}
	return found, nil
}

// manualRefPrefix è il prefisso dell'identificativo che Regia assegna quando manca.
func manualRefPrefix(kind string) string {
	switch kind {
	case "pentest":
		return "PT"
	case "audit":
		return "AUD"
	}
	return "RIL"
}

// CreateManualFinding registra un rilievo a mano su un'applicazione. Solo chi fa sicurezza.
func (s *Service) CreateManualFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ManualFindingInput) (*VulnDetail, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	now := s.now()
	found, err := in.clean(now)
	if err != nil {
		return nil, err
	}
	var appID string
	err = tx.QueryRow(ctx, `select e.id::text from elements e
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		  and (lower(a.code) = lower($1) or e.id = element_ref_id($1) or e.id::text = $1)
		order by (lower(a.code) = lower($1)) desc nulls last limit 1`, in.Application).Scan(&appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidValue("application", "l'applicazione non è nel catalogo")
	}
	if err != nil {
		return nil, err
	}
	ref := in.Reference
	fingerprint := manualSourcePrefix + appID + ":" + strings.ToLower(ref)
	if ref == "" {
		raw := make([]byte, 3)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		ref = manualRefPrefix(in.Kind) + "-" + now.Format("20060102") + "-" + strings.ToUpper(hex.EncodeToString(raw))
		fingerprint = manualSourcePrefix + appID + ":" + strings.ToLower(ref)
	}
	details, _ := json.Marshal(map[string]any{"description": in.Description, "reporter": in.Reporter, "created_by": actor.MemberID})
	var id string
	// Il punto di salvataggio lascia viva la transazione se il rilievo c'è già.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	err = sp.QueryRow(ctx, `insert into findings (tenant_id, fingerprint, source, cve, severity, application_element_id, status, stage,
			first_seen, last_seen, details, package, url)
		values (app_tenant(), $1, $2, $3, $4, $5, 'open', 'open', $6, $7, $8, $9, $10) returning id::text`,
		fingerprint, manualSourcePrefix+in.Kind, ref, in.Severity, appID, found, now, details, in.Title, nullable(in.URL)).Scan(&id)
	if err != nil {
		_ = sp.Rollback(ctx)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return nil, engine.InvalidCode("validation.devsecops.manual_duplicate", "reference", "su questa applicazione c'è già un rilievo con questo identificativo")
		}
		return nil, err
	}
	if err := sp.Commit(ctx); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, to_stage, note)
		values (app_tenant(), $1, $2, $3::uuid, 'manual_created', 'open', $4)`, id, now, nullable(actor.MemberID), in.Reporter); err != nil {
		return nil, err
	}
	// Scadenza e team come per le altre: dalla politica e dall'applicazione.
	pol, err := loadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	if _, err := s.recomputeDue(ctx, tx, pol, ""); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.vuln_manual", "finding", id, map[string]any{
		"application": appID, "kind": in.Kind, "reference": ref, "severity": in.Severity, "title": in.Title}); err != nil {
		return nil, err
	}
	return s.VulnDetail(ctx, tx, actor, id)
}

// manualInfo legge la parte a mano di un finding; nil se viene da uno scanner.
func manualInfo(ctx context.Context, tx pgx.Tx, id string) (*ManualInfo, error) {
	var source, createdBy string
	var raw []byte
	err := tx.QueryRow(ctx, `select f.source, f.details, coalesce(m.display_name, '')
		from findings f left join members m on m.tenant_id = f.tenant_id and m.id::text = f.details ->> 'created_by'
		where f.id::text = $1`, id).Scan(&source, &raw, &createdBy)
	if err != nil {
		return nil, err
	}
	kind, ok := strings.CutPrefix(source, manualSourcePrefix)
	if !ok {
		return nil, nil
	}
	var d struct {
		Description string `json:"description"`
		Reporter    string `json:"reporter"`
	}
	_ = json.Unmarshal(raw, &d)
	return &ManualInfo{Kind: kind, Description: d.Description, Reporter: d.Reporter, CreatedBy: createdBy}, nil
}
