package vulns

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
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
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
	in.Title = core.Clip(strings.TrimSpace(in.Title), 200)
	in.Severity = strings.TrimSpace(in.Severity)
	in.Reference = core.Clip(strings.ToUpper(strings.TrimSpace(in.Reference)), 60)
	in.Description = core.Clip(strings.TrimSpace(in.Description), 4000)
	in.Reporter = core.Clip(strings.TrimSpace(in.Reporter), 200)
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
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	if _, err := s.RecomputeDue(ctx, tx, pol, ""); err != nil {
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
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	if _, err := s.RecomputeDue(ctx, tx, pol, ""); err != nil {
		return nil, err
	}
	return ids, nil
}

// insertManual scrive il rilievo, il suo evento e la voce di audit; restituisce l'id.
func (s *Service) insertManual(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ManualFindingInput) (string, error) {
	if !CanSecure(actor) {
		return "", engine.ErrForbidden
	}
	now := s.NowUTC()
	found, err := in.clean(now)
	if err != nil {
		return "", err
	}
	appID, err := vulnsql.New(tx).FindApplicationByRef(ctx, in.Application)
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
	details, _ := json.Marshal(vulnManualDetails{Description: in.Description, Reporter: in.Reporter, CreatedBy: actor.MemberID})
	reqs := in.RequirementIDs
	if reqs == nil {
		reqs = []string{}
	}
	// Il punto di salvataggio lascia viva la transazione se il rilievo c'è già.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", err
	}
	id, err := vulnsql.New(sp).InsertManualFinding(ctx, vulnsql.InsertManualFindingParams{Fingerprint: fingerprint, Source: manualSourcePrefix + in.Kind,
		Cve: ref, Severity: in.Severity, ApplicationElementID: appID, FirstSeen: found, LastSeen: now, Details: details, Package: in.Title,
		Url: sqlval.OptionalString(strings.TrimSpace(in.URL)), SecurityTestElementID: core.IngestOptional(in.SecurityTestID), RequirementIds: reqs})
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
	if err := vulnsql.New(tx).InsertManualCreatedEvent(ctx, vulnsql.InsertManualCreatedEventParams{FindingID: id, At: now,
		ActorID: sqlval.OptionalString(actor.MemberID), Note: in.Reporter}); err != nil {
		return "", err
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_manual", "finding", id, vulnManualCreatedAudit{
		Application: appID, Kind: in.Kind, Reference: ref, Severity: in.Severity, Title: in.Title, SecurityTest: in.SecurityTestID}); err != nil {
		return "", err
	}
	return id, nil
}

// manualInfo legge la parte a mano di un finding; nil se viene da uno scanner.
func manualInfo(ctx context.Context, tx pgx.Tx, id string) (*ManualInfo, error) {
	q := vulnsql.New(tx)
	row, err := q.ManualFindingSource(ctx, id)
	if err != nil {
		return nil, err
	}
	raw, createdBy, test := row.Details, row.CreatedBy, row.SecurityTestElementID
	kind, ok := strings.CutPrefix(row.Source, manualSourcePrefix)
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
		apps, err := q.SecurityTestApplications(ctx, *test)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			mi.TestApplications = apps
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
	if !CanSecure(actor) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	q := vulnsql.New(tx)
	cur0, err := q.ManualFindingForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	stage, severity, title, ref, raw, appID, test := cur0.Stage, cur0.Severity, cur0.Title, cur0.Ref, cur0.Details, cur0.ApplicationElementID, cur0.SecurityTestElementID
	if !strings.HasPrefix(cur0.Source, manualSourcePrefix) {
		return nil, engine.InvalidCode("validation.devsecops.manual_only", "id", "si correggono solo i rilievi scritti a mano o venuti da un test: gli altri li riscrive il prossimo report dello scanner")
	}
	if slices.Contains([]string{"resolved", "closed", "false_positive", "not_affected"}, stage) {
		return nil, engine.InvalidCode("validation.devsecops.manual_closed", "id", "il rilievo è chiuso: riaprilo per correggerlo")
	}
	var changed vulnManualChanged
	if in.Title != nil {
		t := core.Clip(strings.TrimSpace(*in.Title), 200)
		if t == "" {
			return nil, engine.Required("title", "scrivi che cosa è stato trovato")
		}
		if t != title {
			if err := q.SetManualFindingTitle(ctx, vulnsql.SetManualFindingTitleParams{ID: id, Title: t}); err != nil {
				return nil, err
			}
			changed.Title = &vulnManualChange{From: title, To: t}
		}
	}
	if in.Severity != nil {
		v := strings.TrimSpace(*in.Severity)
		if !slices.Contains([]string{"low", "medium", "high", "critical"}, v) {
			return nil, engine.InvalidValue("severity", "la gravità è low, medium, high oppure critical")
		}
		if v != severity {
			if err := q.SetManualFindingSeverity(ctx, vulnsql.SetManualFindingSeverityParams{ID: id, Severity: v}); err != nil {
				return nil, err
			}
			changed.Severity = &vulnManualChange{From: severity, To: v}
		}
	}
	if in.Description != nil {
		d := core.Clip(strings.TrimSpace(*in.Description), 4000)
		var cur struct {
			Description string `json:"description"`
		}
		_ = json.Unmarshal(raw, &cur)
		if d != cur.Description {
			if err := q.SetManualFindingDescription(ctx, vulnsql.SetManualFindingDescriptionParams{ID: id, Description: d}); err != nil {
				return nil, err
			}
			changed.Description = true
		}
	}
	appChanged := false
	if in.Application != nil && strings.TrimSpace(*in.Application) != "" {
		newApp, err := q.FindApplicationByRef(ctx, strings.TrimSpace(*in.Application))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidValue("application", "l'applicazione non è nel catalogo")
		}
		if err != nil {
			return nil, err
		}
		if newApp != sqlval.Deref(appID) {
			if test != nil {
				inTest, err := q.ApplicationInSecurityTest(ctx, vulnsql.ApplicationInSecurityTestParams{ElementID: *test, ApplicationID: newApp})
				if err != nil {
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
			if err := vulnsql.New(sp).MoveManualFinding(ctx, vulnsql.MoveManualFindingParams{ID: id, ApplicationElementID: newApp,
				Fingerprint: manualSourcePrefix + newApp + ":" + strings.ToLower(ref)}); err != nil {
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
			changed.Application = &vulnManualChange{From: sqlval.Deref(appID), To: newApp}
			appChanged = true
		}
	}
	if changed.none() {
		return s.VulnDetail(ctx, tx, actor, id)
	}
	if err := q.InsertManualEditedEvent(ctx, vulnsql.InsertManualEditedEventParams{FindingID: id, At: s.NowUTC(), ActorID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := vulnAudit(ctx, tx, actor, "devsecops.vuln_manual.update", "finding", id, changed); err != nil {
		return nil, err
	}
	if changed.Severity != nil || appChanged {
		pol, err := LoadVulnPolicy(ctx, tx)
		if err != nil {
			return nil, err
		}
		if _, err := s.RecomputeDue(ctx, tx, pol, ""); err != nil {
			return nil, err
		}
	}
	return s.VulnDetail(ctx, tx, actor, id)
}

// vulnManualDetails è il documento «details» di un rilievo a mano: chi l'ha scritto e le parole del rapporto.
type vulnManualDetails struct {
	Description string `json:"description"`
	Reporter    string `json:"reporter"`
	CreatedBy   string `json:"created_by"`
}

// vulnManualCreatedAudit è il payload del registro alla creazione di un rilievo a mano.
type vulnManualCreatedAudit struct {
	Application  string `json:"application"`
	Kind         string `json:"kind"`
	Reference    string `json:"reference"`
	Severity     string `json:"severity"`
	Title        string `json:"title"`
	SecurityTest string `json:"security_test"`
}

// vulnManualChange è il valore di un campo prima e dopo la correzione.
type vulnManualChange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// vulnManualChanged raccoglie i soli campi corretti: quelli non toccati restano fuori dal payload del registro.
type vulnManualChanged struct {
	Title       *vulnManualChange `json:"title,omitempty"`
	Severity    *vulnManualChange `json:"severity,omitempty"`
	Description bool              `json:"description,omitempty"`
	Application *vulnManualChange `json:"application,omitempty"`
}

func (c vulnManualChanged) none() bool {
	return c.Title == nil && c.Severity == nil && !c.Description && c.Application == nil
}
