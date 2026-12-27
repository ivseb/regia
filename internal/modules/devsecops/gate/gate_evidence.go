package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/gatesql"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/modules/grc"
	"regia/internal/platform/sqlval"
)

// Evidenze automatiche dei controlli GRC (grc.md; devsecops.md §3.5). I rilasci che superano
// controlli in modalità block e le decisioni di gate superate diventano evidenze dei controlli
// GRC mappati da Configurazione → Gate di rilascio, con una scadenza.

const (
	// CollectorRelease identifica le evidenze dei rilasci che superano i controlli in modalità block.
	CollectorRelease = "devsecops.release"
	// CollectorGate identifica le evidenze delle decisioni di cancello superate.
	CollectorGate = "devsecops.gate"
	sourceGate    = "gate"
)

var checkNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._ -]{0,58}$`)

// EvidenceMapItem è una riga della mappatura: una sorgente (un controllo della pipeline o la
// decisione di gate superata) e il controllo GRC che ne riceve l'evidenza.
type EvidenceMapItem struct {
	Source         string `json:"source"` // "check:<nome>" | "gate" | "certification" | "tests"
	Control        string `json:"control"`
	ControlTitle   string `json:"control_title,omitempty"`
	ValidDays      *int   `json:"valid_days"`
	ProductionOnly bool   `json:"production_only"`
}

type controlMap struct {
	Key       string
	validDays *int
}

// SysGRC è l'attore con cui si registrano le evidenze automatiche: la pipeline ha solo i
// permessi di invio, ma la mappatura l'ha decisa chi configura.
func SysGRC(actor engine.Actor) engine.Actor {
	return engine.Actor{AccountID: actor.AccountID, MemberID: actor.MemberID, IP: actor.IP, Permissions: []string{"*"}}
}

// Mapped restituisce, per ogni sorgente di evidenza richiesta, i controlli di conformità mappati su di
// essa (con la validità in giorni); con «production» tiene solo le mappature valide per la produzione.
func (s *Service) Mapped(ctx context.Context, tx pgx.Tx, sources []string, production bool) (map[string][]controlMap, error) {
	out := map[string][]controlMap{}
	if len(sources) == 0 {
		return out, nil
	}
	rows, err := gatesql.New(tx).MappedControls(ctx, gatesql.MappedControlsParams{Sources: sources, Production: production})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.Source] = append(out[r.Source], controlMap{r.Ref, r.ValidDays})
	}
	return out, nil
}

func (s *Service) appKey(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return gatesql.New(tx).ApplicationRef(ctx, id)
}

// record registra le evidenze di una sorgente raggruppando i controlli per durata di validità.
func (s *Service) recordEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, collector, ref, title, summary, link, appKey string,
	at time.Time, maps []controlMap) error {
	groups := map[int][]string{}
	for _, m := range maps {
		d := 0
		if m.validDays != nil {
			d = *m.validDays
		}
		if !slices.Contains(groups[d], m.Key) {
			groups[d] = append(groups[d], m.Key)
		}
	}
	days := make([]int, 0, len(groups))
	for d := range groups {
		days = append(days, d)
	}
	slices.Sort(days)
	for _, d := range days {
		in := grc.AutoEvidence{Collector: collector, ExternalRef: ref, Title: title, Summary: summary, URL: link,
			Application: appKey, Controls: groups[d], OccurredAt: &at}
		if d > 0 {
			in.ExternalRef = fmt.Sprintf("%s:%dg", ref, d)
			in.ValidUntil = at.AddDate(0, 0, d).Format(time.DateOnly)
		}
		if len(in.ExternalRef) > 200 {
			in.ExternalRef = in.ExternalRef[:200]
		}
		_, err := s.GRC.RecordAutomatic(ctx, tx, SysGRC(actor), in)
		var ve *engine.ValidationError
		if err != nil && !errors.As(err, &ve) {
			return err
		}
	}
	return nil
}

// ReleaseEvidence: i controlli block superati di un rilascio diventano evidenze dei controlli
// GRC mappati. Un'evidenza per rilascio e durata di validità; ripetere l'invio non la duplica.
func (s *Service) ReleaseEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID, releaseID, service, version, env string, production bool,
	checks []contract.CheckResult, at time.Time, releaseURL, change string) ([]string, error) {
	if s.GRC == nil || appID == "" {
		return nil, nil
	}
	passed := deploy.BlockPassed(checks)
	sources := make([]string, len(passed))
	for i, n := range passed {
		sources[i] = "check:" + strings.ToLower(n)
	}
	m, err := s.Mapped(ctx, tx, sources, production)
	if err != nil || len(m) == 0 {
		return nil, err
	}
	keys := []string{}
	var all []controlMap
	names := []string{}
	for i, src := range sources {
		if len(m[src]) > 0 {
			all = append(all, m[src]...)
			names = append(names, passed[i])
		}
	}
	for _, c := range all {
		if !slices.Contains(keys, c.Key) {
			keys = append(keys, c.Key)
		}
	}
	appKey, err := s.appKey(ctx, tx, appID)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(strings.Join(names, ",")))
	ref := "release:" + releaseID + ":" + hex.EncodeToString(sum[:4])
	where := "in " + env
	if env == "" {
		// Versione pubblicata: se poi lo stesso rilascio dichiara un ambiente, quella è un'altra evidenza.
		ref, where = ref+":pub", "(pubblicata)"
	}
	summary := fmt.Sprintf("Il rilascio %s %s %s del %s ha superato in modalità block i controlli: %s.", service, version, where, at.Format("02/01/2006"), strings.Join(names, ", "))
	if change != "" {
		summary += " Change " + change + "."
	}
	title := fmt.Sprintf("Rilascio %s %s %s: controlli superati", service, version, where)
	if err := s.recordEvidence(ctx, tx, actor, CollectorRelease, ref, title, summary, vulns.CleanURL(releaseURL), appKey, at, all); err != nil {
		return nil, err
	}
	return keys, nil
}

// gateEvidence: una decisione di gate superata è un'evidenza dei controlli mappati su "gate".
func (s *Service) gateEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, g *GateCtx, out *GateOutcome) error {
	if s.GRC == nil {
		return nil
	}
	st, err := core.LoadSettings(ctx, tx)
	if err != nil {
		return err
	}
	m, err := s.Mapped(ctx, tx, []string{sourceGate}, st.IsProduction(g.env))
	if err != nil || len(m[sourceGate]) == 0 {
		return err
	}
	rules := []string{}
	for _, r := range out.Reasons {
		if r.Label != "" && !slices.Contains(rules, r.Label) {
			rules = append(rules, r.Label)
		}
	}
	summary := fmt.Sprintf("Il gate di rilascio ha dato il via libera a %s in %s%s. Regole soddisfatte: %s.",
		g.app.Key, g.env, versionText(g.in.Version), strings.Join(rules, ", "))
	if g.req != nil {
		summary += " Richiesta " + g.req.Key + "."
	}
	title := fmt.Sprintf("Gate superato: %s in %s", g.app.Key, g.env)
	return s.recordEvidence(ctx, tx, actor, CollectorGate, "gate:"+out.DecisionID, title, summary, s.elementLinkOf("application", g.app.Key, "gate"), g.app.Key, g.now, m[sourceGate])
}

func versionText(v string) string {
	if v == "" {
		return ""
	}
	return " (versione " + v + ")"
}

// ---------------------------------------------------------------------------
// Configurazione della mappatura

// EvidenceConfig è la mappatura con quanto serve a modificarla.
type EvidenceConfig struct {
	Items      []EvidenceMapItem `json:"items"`
	Controls   []ControlOption   `json:"controls"`
	CheckNames []string          `json:"check_names"`
	Enabled    bool              `json:"enabled"` // il modulo della conformità è attivo nel tenant
}

// ControlOption è un controllo GRC scegliibile.
type ControlOption struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

func (s *Service) evidenceConfig(ctx context.Context, tx pgx.Tx) (*EvidenceConfig, error) {
	cfg := &EvidenceConfig{Items: []EvidenceMapItem{}, Controls: []ControlOption{}, CheckNames: []string{}, Enabled: s.GRC != nil}
	q := gatesql.New(tx)
	items, err := q.EvidenceMapItems(ctx)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		cfg.Items = append(cfg.Items, EvidenceMapItem{Source: it.Source, Control: it.Ref, ControlTitle: it.Title, ValidDays: it.ValidDays, ProductionOnly: it.ProductionOnly})
	}
	controls, err := q.ControlOptions(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range controls {
		cfg.Controls = append(cfg.Controls, ControlOption{Key: c.Ref, Title: c.Title})
	}
	// Per i nomi dei controlli si guardano i rilasci e le esecuzioni più recenti, non tutta la storia.
	cfg.CheckNames, err = q.PipelineCheckNames(ctx)
	return cfg, err
}

// hideControls toglie l'elenco e i titoli dei controlli: li legge chi legge la conformità o configura il gate.
func (c *EvidenceConfig) hideControls() {
	c.Controls = []ControlOption{}
	for i := range c.Items {
		c.Items[i].ControlTitle = ""
	}
}

// SaveEvidenceMap sostituisce la mappatura.
func (s *Service) SaveEvidenceMap(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []EvidenceMapItem) (*EvidenceConfig, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if len(items) > 300 {
		return nil, engine.InvalidCode("validation.devsecops.evidence_too_many", "items", "al massimo 300 righe")
	}
	type row struct {
		source, control string
		days            *int
		prod            bool
	}
	rows := []row{}
	seen := map[string]bool{}
	for i, it := range items {
		src := strings.ToLower(strings.TrimSpace(it.Source))
		if name, ok := strings.CutPrefix(src, "check:"); ok {
			name = strings.TrimSpace(name)
			if !checkNameRe.MatchString(name) {
				return nil, engine.InvalidValue("items", "riga %d: nome del controllo non valido", i+1)
			}
			src = "check:" + name
		} else if src != sourceGate && src != SourceCertification && src != SourceTests {
			return nil, engine.InvalidParams("validation.devsecops.evidence_source", "items", map[string]any{"row": i + 1}, "riga %d: la sorgente è un controllo della pipeline, la decisione di gate, la certificazione o i test", i+1)
		}
		if it.ValidDays != nil && (*it.ValidDays < 1 || *it.ValidDays > 3650) {
			return nil, engine.InvalidParams("validation.devsecops.evidence_validity", "items", map[string]any{"row": i + 1}, "riga %d: la validità va da 1 a 3650 giorni", i+1)
		}
		id, err := gatesql.New(tx).ControlByRef(ctx, strings.TrimSpace(it.Control))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.NotFound("items", "", "riga %d: controllo %q inesistente", i+1, it.Control)
		}
		if err != nil {
			return nil, err
		}
		if seen[src+"|"+id] {
			continue
		}
		seen[src+"|"+id] = true
		rows = append(rows, row{src, id, it.ValidDays, it.ProductionOnly})
	}
	q := gatesql.New(tx)
	if err := q.DeleteEvidenceMap(ctx); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if err := q.InsertEvidenceMap(ctx, gatesql.InsertEvidenceMapParams{Source: r.source, ControlElementID: r.control, ValidDays: r.days,
			ProductionOnly: r.prod, CreatedBy: sqlval.OptionalString(strings.TrimSpace(actor.MemberID))}); err != nil {
			return nil, err
		}
	}
	if err := gateAuditPayload(ctx, tx, actor, "devsecops.gate_evidence_map", "gate_evidence_map", "", gateEvidenceMapAudit{Items: len(rows)}); err != nil {
		return nil, err
	}
	return s.evidenceConfig(ctx, tx)
}

// Certificazione del rilascio: un documento di una pagina per numero di change, con le
// versioni rilasciate, gli elementi, i test, Sonar, le CVE al rilascio, la decisione del gate
// e le approvazioni. Si legge sempre dal vivo; «Genera» congela un'istantanea (JSON con hash)
// in release_certifications e, se la conformità ha un controllo mappato sulla sorgente
// «certification», registra un'evidenza GRC automatica.

const (
	// CollectorCertification identifica le evidenze generate con la certificazione del rilascio.
	CollectorCertification = "devsecops.certification"
	// SourceCertification è la sorgente di evidenza registrata alla generazione della certificazione.
	SourceCertification = "certification"
)

// Test del change dalle tabelle generiche dei test (migrazione 0120): test_sets con il numero
// di change, test_set_items con lo stato attuale di ogni test pianificato, test_defects con i
// change dei difetti. Le scrivono il connettore ALM in lettura (origin «alm»), la gestione dei
// test di Regia (origin «native») e la migrazione dello storico (origin «import»). Contano le
// origini dello strumento dei test scelto per l'organizzazione o per l'applicazione
// (test_origin_counts, migrazione 0127); un test set o un difetto di ALM già migrato conta solo
// nella copia migrata (test_set_superseded, test_defect_superseded, migrazione 0129).

const (
	// CollectorTests identifica le evidenze dei test del change.
	CollectorTests = "devsecops.tests"
	// SourceTests è la sorgente di evidenza dei test del change.
	SourceTests = "tests"
)

// pendingFixesFor: per il cancello di rilascio, le correzioni di quelle versioni dei servizi
// che aspettano una firma o sono state respinte.
func pendingFixesFor(ctx context.Context, tx pgx.Tx, svcs, versions []string) (map[string][]string, error) {
	rows, err := remedysql.New(tx).PendingFixesFor(ctx, remedysql.PendingFixesForParams{ServiceIds: svcs, Versions: versions})
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		out[r.ServiceID] = append(out[r.ServiceID], r.Text)
	}
	return out, nil
}
