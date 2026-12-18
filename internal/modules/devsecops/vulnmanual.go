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
	"regia/internal/platform/sqlval"
)

// Rilievi inseriti a mano: quello che uno scanner non trova. Un penetration test, un audit, una
// segnalazione arrivano come documento; chi fa sicurezza li registra qui e da quel momento
// seguono lo stesso percorso delle altre vulnerabilità (scadenza dalla politica, team
// dell'applicazione, presa in carico, eccezione, chiusura). Non hanno un servizio né una
// versione: nessuna analisi li chiude da soli, si chiudono a mano.

// manualSourcePrefix distingue i rilievi a mano nella colonna source dei finding.
const manualSourcePrefix = "manual:"

var manualKinds = []string{"pentest", "audit", "other", "dast", "code_review"}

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
	// SecurityTestID e RequirementIDs li dà il modulo dei test di sicurezza (non arrivano dall'API): il test da cui
	// viene il rilievo e i requisiti che smentisce.
	SecurityTestID string   `json:"-"`
	RequirementIDs []string `json:"-"`
}

// ManualInfo è la parte di un rilievo a mano che le vulnerabilità degli scanner non hanno.
type ManualInfo struct {
	Kind        string `json:"kind"`
	Description string `json:"description"`
	Reporter    string `json:"reporter"`
	CreatedBy   string `json:"created_by"`
	// FromTest: il rilievo viene da un test di sicurezza; TestApplications sono le applicazioni di quel test, fra cui
	// si può spostare (UpdateManualFinding).
	FromTest         bool     `json:"from_test"`
	TestApplications []string `json:"test_applications"`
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
		return now, engine.InvalidValue("kind", "il tipo è pentest, audit, dast, code_review oppure other")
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
	id, err := s.insertManual(ctx, tx, actor, in)
	if err != nil {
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
	return s.VulnDetail(ctx, tx, actor, id)
}

// CreateManualFindings registra più rilievi a mano in una volta (un rapporto di test): le scadenze si calcolano una
// sola volta alla fine. Restituisce gli id dei rilievi, nell'ordine.
func (s *Service) CreateManualFindings(ctx context.Context, tx pgx.Tx, actor engine.Actor, list []ManualFindingInput) ([]string, error) {
	ids := make([]string, 0, len(list))
	for _, in := range list {
		id, err := s.insertManual(ctx, tx, actor, in)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return ids, nil
	}
	pol, err := loadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	if _, err := s.recomputeDue(ctx, tx, pol, ""); err != nil {
		return nil, err
	}
	return ids, nil
}

// insertManual scrive il rilievo, il suo evento e la voce di audit; restituisce l'id.
func (s *Service) insertManual(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ManualFindingInput) (string, error) {
	if !canSecure(actor) {
		return "", engine.ErrForbidden
	}
	now := s.now()
	found, err := in.clean(now)
	if err != nil {
		return "", err
	}
	var appID string
	err = tx.QueryRow(ctx, `select e.id::text from elements e
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		  and (lower(a.code) = lower($1) or e.id = element_ref_id($1) or e.id::text = $1)
		order by (lower(a.code) = lower($1)) desc nulls last limit 1`, in.Application).Scan(&appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidValue("application", "l'applicazione non è nel catalogo")
	}
	if err != nil {
		return "", err
	}
	ref := in.Reference
	fingerprint := manualSourcePrefix + appID + ":" + strings.ToLower(ref)
	if ref == "" {
		raw := make([]byte, 3)
		if _, err := rand.Read(raw); err != nil {
			return "", err
		}
		ref = manualRefPrefix(in.Kind) + "-" + now.Format("20060102") + "-" + strings.ToUpper(hex.EncodeToString(raw))
		fingerprint = manualSourcePrefix + appID + ":" + strings.ToLower(ref)
	}
	details, _ := json.Marshal(map[string]any{"description": in.Description, "reporter": in.Reporter, "created_by": actor.MemberID})
	reqs := in.RequirementIDs
	if reqs == nil {
		reqs = []string{}
	}
	var id string
	// Il punto di salvataggio lascia viva la transazione se il rilievo c'è già.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", err
	}
	err = sp.QueryRow(ctx, `insert into findings (tenant_id, fingerprint, source, cve, severity, application_element_id, status, stage,
			first_seen, last_seen, details, package, url, security_test_element_id, requirement_ids)
		values (app_tenant(), $1, $2, $3, $4, $5, 'open', 'open', $6, $7, $8, $9, $10, $11::uuid, $12::uuid[]) returning id::text`,
		fingerprint, manualSourcePrefix+in.Kind, ref, in.Severity, appID, found, now, details, in.Title, sqlval.NullableTrim(in.URL), sqlval.NullableTrim(in.SecurityTestID), reqs).Scan(&id)
	if err != nil {
		_ = sp.Rollback(ctx)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return "", engine.InvalidCode("validation.devsecops.manual_duplicate", "reference", "su questa applicazione c'è già un rilievo con questo identificativo")
		}
		return "", err
	}
	if err := sp.Commit(ctx); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, to_stage, note)
		values (app_tenant(), $1, $2, $3::uuid, 'manual_created', 'open', $4)`, id, now, sqlval.NullableTrim(actor.MemberID), in.Reporter); err != nil {
		return "", err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.vuln_manual", "finding", id, map[string]any{
		"application": appID, "kind": in.Kind, "reference": ref, "severity": in.Severity, "title": in.Title, "security_test": in.SecurityTestID}); err != nil {
		return "", err
	}
	return id, nil
}

// manualInfo legge la parte a mano di un finding; nil se viene da uno scanner.
func manualInfo(ctx context.Context, tx pgx.Tx, id string) (*ManualInfo, error) {
	var source, createdBy string
	var raw []byte
	var test *string
	err := tx.QueryRow(ctx, `select f.source, f.details, coalesce(m.display_name, ''), f.security_test_element_id::text
		from findings f left join members m on m.tenant_id = f.tenant_id and m.id::text = f.details ->> 'created_by'
		where f.id::text = $1`, id).Scan(&source, &raw, &createdBy, &test)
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
	mi := &ManualInfo{Kind: kind, Description: d.Description, Reporter: d.Reporter, CreatedBy: createdBy, TestApplications: []string{}}
	if test != nil {
		mi.FromTest = true
		if err := tx.QueryRow(ctx, `select coalesce(application_ids::text[], '{}') from ext_security_test where element_id = $1`, *test).Scan(&mi.TestApplications); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return mi, nil
}

// ManualFindingUpdate corregge un rilievo a mano: i campi indicati cambiano, gli altri restano.
type ManualFindingUpdate struct {
	Title       *string `json:"title"`
	Severity    *string `json:"severity"`
	Description *string `json:"description"`
	Application *string `json:"application"`
}

// UpdateManualFinding corregge titolo, gravità, descrizione e applicazione di un rilievo scritto a mano o venuto
// da un test. Non vale per i rilievi degli scanner (il prossimo report li
// riscriverebbe) né per quelli già chiusi. L'applicazione di un rilievo di test resta fra quelle del test.
// Cambiando gravità o applicazione la scadenza si ricalcola dalla politica.
func (s *Service) UpdateManualFinding(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in ManualFindingUpdate) (*VulnDetail, error) {
	if !canSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	var source, stage, severity, title, ref string
	var raw []byte
	var appID, test *string
	err := tx.QueryRow(ctx, `select f.source, f.stage, f.severity, coalesce(f.package, ''), coalesce(f.cve, ''), f.details,
			f.application_element_id::text, f.security_test_element_id::text
		from findings f where f.id = $1 for update`, id).Scan(&source, &stage, &severity, &title, &ref, &raw, &appID, &test)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(source, manualSourcePrefix) {
		return nil, engine.InvalidCode("validation.devsecops.manual_only", "id", "si correggono solo i rilievi scritti a mano o venuti da un test: gli altri li riscrive il prossimo report dello scanner")
	}
	if slices.Contains([]string{"resolved", "closed", "false_positive", "not_affected"}, stage) {
		return nil, engine.InvalidCode("validation.devsecops.manual_closed", "id", "il rilievo è chiuso: riaprilo per correggerlo")
	}
	changed := map[string]any{}
	if in.Title != nil {
		t := clip(strings.TrimSpace(*in.Title), 200)
		if t == "" {
			return nil, engine.Required("title", "scrivi che cosa è stato trovato")
		}
		if t != title {
			if _, err := tx.Exec(ctx, `update findings set package = $2 where id = $1`, id, t); err != nil {
				return nil, err
			}
			changed["title"] = map[string]any{"from": title, "to": t}
		}
	}
	if in.Severity != nil {
		v := strings.TrimSpace(*in.Severity)
		if !slices.Contains([]string{"low", "medium", "high", "critical"}, v) {
			return nil, engine.InvalidValue("severity", "la gravità è low, medium, high oppure critical")
		}
		if v != severity {
			if _, err := tx.Exec(ctx, `update findings set severity = $2 where id = $1`, id, v); err != nil {
				return nil, err
			}
			changed["severity"] = map[string]any{"from": severity, "to": v}
		}
	}
	if in.Description != nil {
		d := clip(strings.TrimSpace(*in.Description), 4000)
		var cur struct {
			Description string `json:"description"`
		}
		_ = json.Unmarshal(raw, &cur)
		if d != cur.Description {
			if _, err := tx.Exec(ctx, `update findings set details = coalesce(details, '{}'::jsonb) || jsonb_build_object('description', $2::text) where id = $1`, id, d); err != nil {
				return nil, err
			}
			changed["description"] = true
		}
	}
	appChanged := false
	if in.Application != nil && strings.TrimSpace(*in.Application) != "" {
		var newApp string
		err := tx.QueryRow(ctx, `select e.id::text from elements e
			join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
			where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			  and (lower(a.code) = lower($1) or e.id = element_ref_id($1) or e.id::text = $1)
			order by (lower(a.code) = lower($1)) desc nulls last limit 1`, strings.TrimSpace(*in.Application)).Scan(&newApp)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidValue("application", "l'applicazione non è nel catalogo")
		}
		if err != nil {
			return nil, err
		}
		if newApp != sqlval.Deref(appID) {
			if test != nil {
				var inTest bool
				if err := tx.QueryRow(ctx, `select coalesce($2 = any(application_ids::text[]), false) from ext_security_test where element_id = $1`, *test, newApp).Scan(&inTest); err != nil {
					return nil, err
				}
				if !inTest {
					return nil, engine.InvalidCode("validation.sectest.finding_app", "application", "l'applicazione non fa parte del test")
				}
			}
			sp, err := tx.Begin(ctx)
			if err != nil {
				return nil, err
			}
			if _, err := sp.Exec(ctx, `update findings set application_element_id = $2, fingerprint = $3 where id = $1`, id, newApp, manualSourcePrefix+newApp+":"+strings.ToLower(ref)); err != nil {
				_ = sp.Rollback(ctx)
				var pg *pgconn.PgError
				if errors.As(err, &pg) && pg.Code == "23505" {
					return nil, engine.InvalidCode("validation.devsecops.manual_duplicate", "application", "su questa applicazione c'è già un rilievo con questo identificativo")
				}
				return nil, err
			}
			if err := sp.Commit(ctx); err != nil {
				return nil, err
			}
			changed["application"] = map[string]any{"from": sqlval.Deref(appID), "to": newApp}
			appChanged = true
		}
	}
	if len(changed) == 0 {
		return s.VulnDetail(ctx, tx, actor, id)
	}
	if _, err := tx.Exec(ctx, `insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, note)
		values (app_tenant(), $1, $2, $3::uuid, 'manual_edited', '')`, id, s.now(), sqlval.NullableTrim(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.vuln_manual.update", "finding", id, changed); err != nil {
		return nil, err
	}
	if _, sevChanged := changed["severity"]; sevChanged || appChanged {
		pol, err := loadVulnPolicy(ctx, tx)
		if err != nil {
			return nil, err
		}
		if _, err := s.recomputeDue(ctx, tx, pol, ""); err != nil {
			return nil, err
		}
	}
	return s.VulnDetail(ctx, tx, actor, id)
}
