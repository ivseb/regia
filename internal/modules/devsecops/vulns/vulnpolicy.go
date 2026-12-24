package vulns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/coresql"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/sqlval"
)

// Politica di SLA delle vulnerabilità. Una tabella di giorni per
// gravità × criticità dell'applicazione, due fattori percentuali (funzione critica DORA ed
// esposizione su Internet) e le regole di escalation. La scadenza di una vulnerabilità è
// «prima rilevazione + giorni» e si ricalcola quando cambiano la politica, la criticità o
// l'esposizione dell'applicazione.

// VulnSeverities e VulnCriticalities sono le righe e le colonne della tabella degli SLA.
var (
	VulnSeverities    = []string{"critical", "high", "medium", "low"}
	VulnCriticalities = []string{"critical", "high", "medium", "low", "none"}
)

// OpenStages: gli stadi in cui una vulnerabilità è ancora da correggere e il tempo scorre.
const OpenStages = `('open','taken','in_progress')`

// Escalation: un passo avvisa i destinatari quando la scadenza è a Days giorni (negativo =
// prima, 0 = alla scadenza, positivo = dopo). I destinatari sono ruoli sulla vulnerabilità:
// assignee, team (tutto il team), team_lead (referente), unit_manager (responsabile
// dell'unità del team), parent_manager (responsabile dell'unità sopra) o group:<id>.
type EscStep struct {
	Name string   `json:"name"`
	Days int      `json:"days"`
	To   []string `json:"to"`
}

// VulnPolicy è la politica del tenant.
type VulnPolicy struct {
	Matrix              map[string]map[string]*int `json:"matrix"`
	DoraPercent         int                        `json:"dora_percent"`
	ExposedPercent      int                        `json:"exposed_percent"`
	ExposureField       string                     `json:"exposure_field"`
	ExposureValues      []string                   `json:"exposure_values"`
	SoonDays            int                        `json:"soon_days"`
	AutoAssign          bool                       `json:"auto_assign"`
	ExceptionNoticeDays int                        `json:"exception_notice_days"`
	MaxExceptionDays    int                        `json:"max_exception_days"`
	Escalation          []EscStep                  `json:"escalation"`
	// SecondPerson: da quale gravità «non ci riguarda» e «falso positivo» aspettano la conferma di una seconda persona
	// della sicurezza (off, critical, high). I problemi già usati in attacchi rientrano sempre, se non è off.
	SecondPerson string `json:"second_person"`
	// ExploitedDays: giorni per correggere un problema già usato in attacchi; vuoto = vale la tabella.
	ExploitedDays *int `json:"exploited_days"`
	// PublicLists: Regia guarda da sola gli elenchi pubblici dei problemi usati in attacchi (MarkExploited).
	PublicLists bool `json:"public_lists"`
	// SecretDays: giorni per revocare un segreto ancora valido; vuoto = vale la tabella.
	SecretDays *int `json:"secret_days"`
	// ValidSecretWaivers: un segreto ancora valido si può mettere in eccezione. Di partenza no: si revoca.
	ValidSecretWaivers bool       `json:"valid_secret_waivers"`
	UpdatedAt          *time.Time `json:"updated_at"`
	Default            bool       `json:"default"`
}

func ip(n int) *int { return &n }

func intOf(n *int32) *int {
	if n == nil {
		return nil
	}
	return ip(int(*n))
}

func int32Of(n *int) *int32 {
	if n == nil {
		return nil
	}
	v := int32(*n)
	return &v
}

// DefaultVulnPolicy: valori di partenza, modificabili per tenant.
func DefaultVulnPolicy() VulnPolicy {
	return VulnPolicy{
		Matrix: map[string]map[string]*int{
			"critical": {"critical": ip(3), "high": ip(7), "medium": ip(14), "low": ip(30), "none": ip(14)},
			"high":     {"critical": ip(7), "high": ip(14), "medium": ip(30), "low": ip(60), "none": ip(30)},
			"medium":   {"critical": ip(30), "high": ip(45), "medium": ip(90), "low": ip(120), "none": ip(90)},
			"low":      {"critical": ip(90), "high": ip(120), "medium": ip(180), "low": nil, "none": ip(180)},
		},
		DoraPercent: 50, ExposedPercent: 75, ExposureValues: []string{"true", "sì", "si", "internet", "esposta", "pubblica"},
		SoonDays: 7, AutoAssign: true, ExceptionNoticeDays: 14, MaxExceptionDays: 180,
		Escalation: []EscStep{
			{Name: "Preavviso", Days: -7, To: []string{"assignee", "team_lead"}},
			{Name: "Scaduta", Days: 0, To: []string{"assignee", "team", "team_lead"}},
			{Name: "Primo livello sopra", Days: 7, To: []string{"unit_manager"}},
			{Name: "Livello superiore", Days: 21, To: []string{"parent_manager"}},
		},
		SecondPerson: SecondPersonOff,
		Default:      true,
	}
}

// Valori di VulnPolicy.SecondPerson.
const (
	SecondPersonOff      = "off"
	SecondPersonCritical = "critical"
	SecondPersonHigh     = "high"
)

// LoadVulnPolicy legge la politica sulle vulnerabilità (matrice, scalate, soglie); senza riga
// salvata dà DefaultVulnPolicy.
func LoadVulnPolicy(ctx context.Context, tx pgx.Tx) (VulnPolicy, error) {
	p := DefaultVulnPolicy()
	row, err := coresql.New(tx).VulnPolicyRow(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.DoraPercent, p.ExposedPercent, p.ExposureValues, p.SoonDays, p.AutoAssign = int(row.DoraPercent), int(row.ExposedPercent), row.ExposureValues, int(row.SoonDays), row.AutoAssign
	p.ExceptionNoticeDays, p.MaxExceptionDays, p.UpdatedAt = int(row.ExceptionNoticeDays), int(row.MaxExceptionDays), &row.UpdatedAt
	p.SecondPerson, p.ExploitedDays, p.PublicLists = row.SecondPerson, intOf(row.ExploitedDays), row.PublicLists
	p.SecretDays, p.ValidSecretWaivers = intOf(row.SecretDays), row.ValidSecretWaivers
	p.Default = false
	p.ExposureField = sqlval.Deref(row.ExposureField)
	p.Matrix = nil
	if err := json.Unmarshal(row.Matrix, &p.Matrix); err != nil {
		return p, err
	}
	p.Escalation = []EscStep{}
	if err := json.Unmarshal(row.Escalation, &p.Escalation); err != nil {
		return p, err
	}
	if p.ExposureValues == nil {
		p.ExposureValues = []string{}
	}
	return p, nil
}

var groupRe = regexp.MustCompile(`^group:[0-9a-f-]{36}$`)

// validate normalizza e controlla la politica; i gruppi citati devono esistere.
// I parametri di traduzione degli errori sono mappe per costruzione di engine.InvalidParams.
func (p *VulnPolicy) validate(ctx context.Context, tx pgx.Tx) error {
	if err := p.normalizeMatrix(); err != nil {
		return err
	}
	if p.DoraPercent < 10 || p.DoraPercent > 300 || p.ExposedPercent < 10 || p.ExposedPercent > 300 {
		return engine.OutOfRange("percent", 10, 300, "le percentuali vanno da 10 a 300")
	}
	if p.SoonDays < 1 || p.SoonDays > 90 {
		return engine.OutOfRange("soon_days", 1, 90, "«in scadenza» vale da 1 a 90 giorni")
	}
	if p.ExceptionNoticeDays < 0 || p.ExceptionNoticeDays > 120 {
		return engine.OutOfRange("exception_notice_days", 0, 120, "preavviso tra 0 e 120 giorni")
	}
	if p.MaxExceptionDays < 1 || p.MaxExceptionDays > 1095 {
		return engine.OutOfRange("max_exception_days", 1, 1095, "durata massima tra 1 e 1095 giorni")
	}
	if p.ExploitedDays != nil && (*p.ExploitedDays < 1 || *p.ExploitedDays > 90) {
		return engine.OutOfRange("exploited_days", 1, 90, "i problemi già usati in attacchi si correggono in 1-90 giorni")
	}
	if p.SecretDays != nil && (*p.SecretDays < 1 || *p.SecretDays > 90) {
		return engine.OutOfRange("secret_days", 1, 90, "un segreto ancora valido si revoca in 1-90 giorni")
	}
	if p.SecondPerson == "" {
		p.SecondPerson = SecondPersonOff
	}
	if !slices.Contains([]string{SecondPersonOff, SecondPersonCritical, SecondPersonHigh}, p.SecondPerson) {
		return engine.InvalidValue("second_person", "la conferma vale da critical, da high o è off")
	}
	if err := p.normalizeExposure(ctx, tx); err != nil {
		return err
	}
	if len(p.Escalation) > 8 {
		return engine.InvalidCode("validation.devsecops.escalation_too_many", "escalation", "al massimo 8 passi")
	}
	for i := range p.Escalation {
		if err := p.validateEscalationStep(ctx, tx, i); err != nil {
			return err
		}
	}
	if p.Escalation == nil {
		p.Escalation = []EscStep{}
	}
	return nil
}

// normalizeMatrix riempie la matrice con tutte le combinazioni di gravità e criticità e ne controlla i giorni.
func (p *VulnPolicy) normalizeMatrix() error {
	m := map[string]map[string]*int{}
	for _, sev := range VulnSeverities {
		m[sev] = map[string]*int{}
		for _, crit := range VulnCriticalities {
			var v *int
			if p.Matrix != nil && p.Matrix[sev] != nil {
				v = p.Matrix[sev][crit]
			}
			if v != nil && (*v < 1 || *v > 3650) {
				return engine.InvalidParams("validation.devsecops.vuln_days_range", "matrix", map[string]any{"severity": sev, "criticality": crit}, "i giorni vanno da 1 a 3650 (gravità %s, criticità %s)", sev, crit)
			}
			m[sev][crit] = v
		}
	}
	p.Matrix = m
	return nil
}

func (p *VulnPolicy) normalizeExposure(ctx context.Context, tx pgx.Tx) error {
	p.ExposureField = strings.TrimSpace(p.ExposureField)
	if p.ExposureField != "" {
		ok, err := coresql.New(tx).CustomFieldExists(ctx, p.ExposureField)
		if err != nil {
			return err
		}
		if !ok {
			return engine.NotFound("exposure_field", "field", "campo personalizzato inesistente: %s", p.ExposureField)
		}
	}
	vals := []string{}
	for _, v := range p.ExposureValues {
		if v = strings.ToLower(core.Clip(v, 60)); v != "" && !slices.Contains(vals, v) && len(vals) < 20 {
			vals = append(vals, v)
		}
	}
	if p.ExposureField != "" && len(vals) == 0 {
		return engine.Required("exposure_values", "indica almeno un valore che significa «esposta su Internet»")
	}
	p.ExposureValues = vals
	return nil
}

func (p *VulnPolicy) validateEscalationStep(ctx context.Context, tx pgx.Tx, i int) error {
	st := &p.Escalation[i]
	st.Name = core.Clip(st.Name, 60)
	if st.Name == "" {
		return engine.Required("escalation", "passo %d: serve un nome", i+1)
	}
	if st.Days < -90 || st.Days > 365 {
		return engine.InvalidParams("validation.devsecops.escalation_step_days", "escalation", map[string]any{"step": i + 1}, "passo %d: i giorni vanno da -90 a 365", i+1)
	}
	if i > 0 && st.Days <= p.Escalation[i-1].Days {
		return engine.InvalidParams("validation.devsecops.escalation_order", "escalation", map[string]any{"step": i + 1}, "i passi vanno in ordine di tempo (il passo %d non è dopo il precedente)", i+1)
	}
	if len(st.To) == 0 {
		return engine.InvalidParams("validation.devsecops.escalation_step_notify", "escalation", map[string]any{"step": i + 1}, "passo %d: indica chi avvisare", i+1)
	}
	seen := []string{}
	for _, to := range st.To {
		switch {
		case to == "assignee" || to == "team" || to == "team_lead" || to == "unit_manager" || to == "parent_manager":
		case groupRe.MatchString(to):
			ok, err := coresql.New(tx).GroupExists(ctx, strings.TrimPrefix(to, "group:"))
			if err != nil {
				return err
			}
			if !ok {
				return engine.NotFound("escalation", "", "passo %d: gruppo inesistente", i+1)
			}
		default:
			return engine.InvalidValue("escalation", "passo %d: destinatario %q non valido", i+1, to)
		}
		if !slices.Contains(seen, to) {
			seen = append(seen, to)
		}
	}
	st.To = seen
	return nil
}

// GetVulnPolicy restituisce la politica del tenant (o quella di partenza).
func (s *Service) GetVulnPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor) (VulnPolicy, error) {
	return LoadVulnPolicy(ctx, tx)
}

// SaveVulnPolicy salva la politica e ricalcola le scadenze delle vulnerabilità aperte.
func (s *Service) SaveVulnPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, in VulnPolicy) (VulnPolicy, int, error) {
	if !core.CanConfigure(actor) {
		return VulnPolicy{}, 0, engine.ErrForbidden
	}
	if err := in.validate(ctx, tx); err != nil {
		return VulnPolicy{}, 0, err
	}
	prev, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return VulnPolicy{}, 0, err
	}
	rawM, _ := json.Marshal(in.Matrix)
	rawE, _ := json.Marshal(in.Escalation)
	// Le soglie sono già state limitate da validate (al più 1095 giorni, 300 per cento).
	if err := coresql.New(tx).SaveVulnPolicyRow(ctx, coresql.SaveVulnPolicyRowParams{Matrix: rawM, DoraPercent: int32(in.DoraPercent), ExposedPercent: int32(in.ExposedPercent),
		ExposureField: core.IngestOptional(in.ExposureField), ExposureValues: in.ExposureValues, SoonDays: int32(in.SoonDays), AutoAssign: in.AutoAssign,
		ExceptionNoticeDays: int32(in.ExceptionNoticeDays), MaxExceptionDays: int32(in.MaxExceptionDays), Escalation: rawE, UpdatedBy: core.IngestOptional(actor.MemberID),
		SecondPerson: in.SecondPerson, Now: s.NowUTC(), ExploitedDays: int32Of(in.ExploitedDays), PublicLists: in.PublicLists,
		SecretDays: int32Of(in.SecretDays), ValidSecretWaivers: in.ValidSecretWaivers}); err != nil {
		return VulnPolicy{}, 0, err
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return pol, 0, err
	}
	if _, err := s.MarkExploited(ctx, tx, pol, ""); err != nil {
		return pol, 0, err
	}
	n, err := s.RecomputeDue(ctx, tx, pol, "")
	if err != nil {
		return pol, 0, err
	}
	// La politica è cambiata: i passi di escalation già notificati si rivalutano da capo.
	if err := coresql.New(tx).ResetFindingNoticeLevels(ctx); err != nil {
		return pol, 0, err
	}
	// «before» è il «prima» completo: «Ripristina questi valori» (docs/development/restore-version.md).
	return pol, n, core.AuditDeployPayload(ctx, tx, actor, "devsecops.vuln_policy", "vuln_policy", "",
		vulnPolicyAudit{Recomputed: n, DoraPercent: pol.DoraPercent, ExposedPercent: pol.ExposedPercent, Steps: len(pol.Escalation), Before: prev})
}

// RecomputeDue calcola scadenza e team delle vulnerabilità da correggere (di un servizio,
// o di tutti con serviceID vuoto). Restituisce quante righe sono cambiate. Il calcolo è in SQL
// (vuln_deadlines), lo stesso dell'anteprima di una proposta.
func (s *Service) RecomputeDue(ctx context.Context, tx pgx.Tx, p VulnPolicy, serviceID string) (int, error) {
	raw, err := json.Marshal(p.Matrix)
	if err != nil {
		return 0, err
	}
	n, err := vulnsql.New(tx).RecomputeDeadlines(ctx, vulnsql.RecomputeDeadlinesParams{AutoAssign: p.AutoAssign, Matrix: raw, DoraPercent: int32(p.DoraPercent),
		ExposedPercent: int32(p.ExposedPercent), ExposureField: p.ExposureField, ExposureValues: p.ExposureValues, ExploitedDays: int32Of(p.ExploitedDays), SecretDays: int32Of(p.SecretDays), ServiceID: core.IngestOptional(serviceID)})
	return int(n), err
}

// RecomputeDueForApp ricalcola subito scadenze e team delle vulnerabilità aperte di
// un'applicazione quando ne cambiano criticità, funzione critica o team. Il campo di
// esposizione (campo personalizzato dell'elemento) non passa di qui: lo coglie il giro periodico.
// Un rilievo a mano non ha servizio: l'identificativo vuoto fa ricalcolare tutto.
func (s *Service) RecomputeDueForApp(ctx context.Context, tx pgx.Tx, appID string) error {
	// Testuale: le fasi aperte sono un frammento condiviso (openStages).
	rows, err := tx.Query(ctx, `select distinct coalesce(service_id::text, '') from findings
		where application_element_id = $1 and stage in `+OpenStages, appID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) == 0 {
		return err
	}
	pol, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := s.RecomputeDue(ctx, tx, pol, id); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Anteprima: quante vulnerabilità aperte scadrebbero con la politica proposta.

// PreviewCell è una casella della tabella degli SLA con le vulnerabilità che ci cadono.
type PreviewCell struct {
	Severity    string `json:"severity"`
	Criticality string `json:"criticality"`
	Open        int    `json:"open"`
	Overdue     int    `json:"overdue"`
	Soon        int    `json:"soon"`
}

// PreviewTotals sono i totali delle vulnerabilità da correggere.
type PreviewTotals struct {
	Open    int `json:"open"`
	NoSLA   int `json:"no_sla"`
	Overdue int `json:"overdue"`
	Soon    int `json:"soon"`
}

// PolicyPreview confronta la politica salvata con quella proposta.
type PolicyPreview struct {
	Cells    []PreviewCell `json:"cells"`
	Proposed PreviewTotals `json:"proposed"`
	Current  PreviewTotals `json:"current"`
	// Apps: le applicazioni con più scadute con la politica proposta (al massimo 5).
	Apps []PreviewApp `json:"apps"`
}

// PreviewApp è il conto di un'applicazione nell'anteprima.
type PreviewApp struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Overdue int    `json:"overdue"`
	Now     int    `json:"now"`
}

// Le «info» restano fuori, come nel cruscotto: senza riga nella tabella contavano come «senza SLA»
// e il totale non tornava con quello delle vulnerabilità da correggere.
func (s *Service) previewTotals(ctx context.Context, tx pgx.Tx, p VulnPolicy) (map[[2]string]*PreviewCell, PreviewTotals, error) {
	var tot PreviewTotals
	raw, err := json.Marshal(p.Matrix)
	if err != nil {
		return nil, tot, err
	}
	rows, err := vulnsql.New(tx).DeadlinePreview(ctx, vulnsql.DeadlinePreviewParams{Matrix: raw, DoraPercent: int32(p.DoraPercent), ExposedPercent: int32(p.ExposedPercent),
		ExposureField: p.ExposureField, ExposureValues: p.ExposureValues, ExploitedDays: int32Of(p.ExploitedDays), SecretDays: int32Of(p.SecretDays), Now: s.NowUTC(), SoonDays: int32(p.SoonDays)})
	if err != nil {
		return nil, tot, err
	}
	cells := map[[2]string]*PreviewCell{}
	for _, r := range rows {
		c := &PreviewCell{Severity: r.Severity, Criticality: r.Criticality, Open: int(r.Open), Overdue: int(r.Overdue), Soon: int(r.Soon)}
		cells[[2]string{r.Severity, r.Criticality}] = c
		tot.Open += c.Open
		tot.NoSLA += int(r.NoSla)
		tot.Overdue += c.Overdue
		tot.Soon += c.Soon
	}
	return cells, tot, nil
}

// PreviewVulnPolicy calcola l'effetto della politica proposta sulle vulnerabilità di oggi,
// senza salvare nulla.
func (s *Service) PreviewVulnPolicy(ctx context.Context, tx pgx.Tx, actor engine.Actor, in VulnPolicy) (*PolicyPreview, error) {
	if !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := in.validate(ctx, tx); err != nil {
		return nil, err
	}
	cur, err := LoadVulnPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	cells, proposed, err := s.previewTotals(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	_, current, err := s.previewTotals(ctx, tx, cur)
	if err != nil {
		return nil, err
	}
	out := &PolicyPreview{Cells: []PreviewCell{}, Proposed: proposed, Current: current, Apps: []PreviewApp{}}
	for _, sev := range VulnSeverities {
		for _, crit := range VulnCriticalities {
			c := cells[[2]string{sev, crit}]
			if c == nil {
				c = &PreviewCell{Severity: sev, Criticality: crit}
			}
			out.Cells = append(out.Cells, *c)
		}
	}
	// Per applicazione: scadute con la politica proposta e con quella attuale.
	raw, err := json.Marshal(in.Matrix)
	if err != nil {
		return nil, err
	}
	apps, err := vulnsql.New(tx).DeadlinePreviewApplications(ctx, vulnsql.DeadlinePreviewApplicationsParams{Matrix: raw, DoraPercent: int32(in.DoraPercent),
		ExposedPercent: int32(in.ExposedPercent), ExposureField: in.ExposureField, ExposureValues: in.ExposureValues, ExploitedDays: int32Of(in.ExploitedDays), SecretDays: int32Of(in.SecretDays), Now: s.NowUTC()})
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		out.Apps = append(out.Apps, PreviewApp{Key: a.Ref, Name: a.Title, Overdue: int(a.Overdue)})
	}
	for i := range out.Apps {
		// Testuale: conteggio e fasi aperte sono frammenti condivisi (countVulns, openStages, findingNotArchived).
		err := tx.QueryRow(ctx, `select `+CountVulns("")+` from findings f join elements e on e.tenant_id = f.tenant_id and e.id = f.application_element_id
			join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
			where f.stage in `+OpenStages+FindingNotArchived+` and f.due_at < $2 and e.id = element_ref_id($1)`, out.Apps[i].Key, s.NowUTC()).Scan(&out.Apps[i].Now)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// sevScore: punteggio di rischio di una gravità, per le soglie delle approvazioni.
func sevScore(sev string) int {
	switch sev {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	}
	return 1
}

func daysText(n int) string {
	if n == 1 {
		return "1 giorno"
	}
	return fmt.Sprintf("%d giorni", n)
}

type vulnPolicyAudit struct {
	Recomputed     int        `json:"recomputed"`
	DoraPercent    int        `json:"dora_percent"`
	ExposedPercent int        `json:"exposed_percent"`
	Steps          int        `json:"steps"`
	Before         VulnPolicy `json:"before"`
}
