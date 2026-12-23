package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/masking"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/modules/grc"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/risk"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// Tipi di documento.
const (
	DocPolicy  = "policy"
	DocRunbook = "runbook"
)

// GRCDraftInput chiede una bozza. Source: chiave di un controllo o di un rischio, oppure
// «req:<id>» per un requisito normativo.
type GRCDraftInput struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Hint   string `json:"hint,omitempty"`
}

// GRCDraftResult è la bozza da rivedere.
type GRCDraftResult struct {
	Kind   string      `json:"kind"`
	Source GRCSource   `json:"source"`
	Title  string      `json:"title"`
	Text   string      `json:"text"`
	Refs   []tools.Ref `json:"refs"`
	// Unverified: chiavi citate che non esistono o la persona non vede (restano testo).
	Unverified int      `json:"unverified,omitempty"`
	Tools      []string `json:"tools,omitempty"`
	Status     Status   `json:"status"`
}

// GRCSource è da dove nasce la bozza.
type GRCSource struct {
	Kind  string `json:"kind"` // control | risk | requirement
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

const grcDraftTask = GRCDraftMarker + ` (%s) a partire dai dati fra <data source="source">. Struttura:
%s
Regole della bozza:
- Markdown con titoli «##», frasi brevi, elenchi dove servono; niente premesse né commenti fuori dal documento.
- Cita i controlli, i rischi, le applicazioni e gli altri elementi con la loro chiave e i requisiti con il riferimento (dora:Art. 9), solo se esistono nei dati o negli strumenti.
- Ruoli e frequenze: usa quelli che risultano dai dati (responsabile, frequenza del controllo); dove mancano scrivi «da definire», senza inventare nomi.
- È una bozza: la rivede la persona e la approvano revisori e approvatori del documento.`

var grcDraftStructure = map[string]string{
	DocPolicy: `## Scopo
## Ambito di applicazione
## Riferimenti normativi e controlli
## Regole
## Ruoli e responsabilità (tabella ruolo · responsabilità)
## Frequenze e verifiche (tabella attività · frequenza · evidenza attesa)
## Eccezioni
## Revisione del documento`,
	DocRunbook: `## Servizio, responsabile e reperibilità
## Quando si usa (segnali e soglie)
## Prima di iniziare (accessi, strumenti)
## Passi (elenco numerato, con chi fa cosa)
## Verifiche dopo l'intervento
## Escalation e comunicazioni
## Evidenze da conservare (per i controlli citati)
## Riferimenti (controlli, requisiti, elementi del grafo)`,
}

const grcDraftSteps = 6

// grcSource legge la fonte della bozza con i permessi della persona.
func (s *Service) grcSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*GRCSource, string, []string, error) {
	ref = strings.TrimSpace(ref)
	if id, ok := strings.CutPrefix(ref, "req:"); ok {
		return s.grcRequirementSource(ctx, tx, actor, id)
	}
	var b strings.Builder
	var keys []string
	el, err := s.o.Tools.Engine.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, "", nil, grcErr(err)
	}
	keys = append(keys, el.Key)
	src := &GRCSource{ID: el.ID, Key: el.Key, Title: el.Title}
	switch el.TypeKey {
	case grc.ControlType:
		src.Kind = "control"
		cv, err := s.o.GRC.GRC.Control(ctx, tx, actor, el.ID)
		if err != nil {
			return nil, "", nil, grcErr(err)
		}
		keys = grcControlSourceText(&b, cv, keys)
	case "risk":
		src.Kind = "risk"
		if s.o.GRC.Risk == nil {
			return nil, "", nil, ErrForbidden
		}
		rv, err := s.o.GRC.Risk.RiskView(ctx, tx, actor, el.ID)
		if err != nil {
			return nil, "", nil, grcErr(err)
		}
		keys = grcRiskSourceText(&b, rv, el, keys)
	default:
		return nil, "", nil, invalid("source", "ai.grc_source_invalid", "la bozza nasce da un controllo, da un rischio o da un requisito normativo")
	}
	return src, b.String(), keys, nil
}

// grcRequirementSource legge un requisito normativo con i controlli che lo coprono.
func (s *Service) grcRequirementSource(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*GRCSource, string, []string, error) {
	var b strings.Builder
	var keys []string
	r, err := s.o.GRC.GRC.Requirement(ctx, tx, actor, strings.TrimSpace(id))
	if err != nil {
		return nil, "", nil, grcErr(err)
	}
	src := &GRCSource{Kind: "requirement", ID: r.ID, Key: r.Framework.Key + ":" + r.Ref, Title: r.Title}
	fmt.Fprintf(&b, "requisito normativo: %s:%s\nnormativa: %s %s\ntitolo: %s\n", r.Framework.Key, r.Ref, r.Framework.Name, r.Framework.Version, r.Title)
	if strings.TrimSpace(r.Summary) != "" {
		fmt.Fprintf(&b, "testo o sintesi:\n%s\n", clip.Runes(strings.TrimSpace(r.Summary), 4000))
	}
	b.WriteString("controlli che lo coprono:\n")
	for _, c := range r.Controls {
		fmt.Fprintf(&b, "- %s · %s · copertura %s · responsabile: %s\n", c.Key, clip.Runes(c.Title, 200), c.Coverage, c.Owner)
		keys = append(keys, c.Key)
	}
	if len(r.Controls) == 0 {
		b.WriteString("- nessuno\n")
	}
	return src, b.String(), keys, nil
}

// grcControlSourceText descrive il controllo come fonte della bozza e aggiunge le chiavi delle evidenze.
func grcControlSourceText(b *strings.Builder, cv *grc.ControlView, keys []string) []string {
	owner := cv.Owner
	if owner == "" {
		owner = "da definire"
	}
	fmt.Fprintf(b, "controllo: %s\ntitolo: %s\nresponsabile: %s\nfrequenza di verifica: %s\ntipo: %s\nautomazione: %s\nefficacia: %s\n",
		cv.Key, cv.Title, owner, cv.Frequency, cv.Kind, cv.Automation, cv.Effectiveness)
	if strings.TrimSpace(cv.Text) != "" {
		fmt.Fprintf(b, "descrizione:\n%s\n", clip.Runes(strings.TrimSpace(cv.Text), 4000))
	}
	b.WriteString("requisiti coperti:\n")
	for _, r := range cv.Mapped {
		fmt.Fprintf(b, "- %s · %s\n", r.Ref, clip.Runes(r.Title, 200))
	}
	b.WriteString("evidenze:\n")
	for _, e := range cv.Evidence {
		fmt.Fprintf(b, "- %s · %s · %s\n", e.Key, clip.Runes(e.Title, 200), e.Status)
		keys = append(keys, e.Key)
	}
	return keys
}

// grcRiskSourceText descrive il rischio come fonte della bozza e aggiunge le chiavi degli elementi collegati.
func grcRiskSourceText(b *strings.Builder, rv *risk.RiskView, el *engine.Element, keys []string) []string {
	owner := "da definire"
	if rv.Owner != nil {
		owner = *rv.Owner
	}
	fmt.Fprintf(b, "rischio: %s\ntitolo: %s\ncategoria: %s\ntitolare: %s\ntrattamento: %s\n", rv.Key, el.Title, rv.Category, owner, rv.TreatmentName)
	if rv.Inherent != nil {
		fmt.Fprintf(b, "rischio inerente: %s × %s\n", rv.Inherent.LikelihoodName, rv.Inherent.ImpactName)
	}
	if rv.Residual != nil {
		fmt.Fprintf(b, "rischio residuo: %s × %s\n", rv.Residual.LikelihoodName, rv.Residual.ImpactName)
	}
	if strings.TrimSpace(rv.TreatmentPlan) != "" {
		fmt.Fprintf(b, "piano di trattamento:\n%s\n", clip.Runes(strings.TrimSpace(rv.TreatmentPlan), 3000))
	}
	if strings.TrimSpace(el.BodyText) != "" {
		fmt.Fprintf(b, "descrizione:\n%s\n", clip.Runes(strings.TrimSpace(el.BodyText), 4000))
	}
	for name, list := range map[string][]risk.Ref{"riguarda": rv.Targets, "controlli che lo mitigano": rv.Controls, "incidenti in cui si è concretizzato": rv.Incidents} {
		if len(list) == 0 {
			continue
		}
		fmt.Fprintf(b, "%s:\n", name)
		for _, r := range list {
			fmt.Fprintf(b, "- %s · %s\n", r.Key, clip.Runes(r.Title, 200))
			keys = append(keys, r.Key)
		}
	}
	return keys
}

// GRCDraft scrive la bozza di una policy o di un runbook (funzione «grc»). La persona la rivede e
// la salva con GRCDraftSave: qui non si scrive niente.
func (s *Service) GRCDraft(ctx context.Context, tenantID string, actor engine.Actor, lang string, in GRCDraftInput) (*GRCDraftResult, error) {
	if err := s.grcReady(actor); err != nil {
		return nil, err
	}
	if in.Kind != DocPolicy && in.Kind != DocRunbook {
		return nil, invalid("kind", "ai.grc_kind_invalid", "tipo di documento sconosciuto: policy o runbook")
	}
	in.Hint = strings.TrimSpace(in.Hint)
	if utf8.RuneCountInString(in.Hint) > maxHint {
		return nil, invalid("hint", "ai.hint_invalid", "indicazioni troppo lunghe (al massimo 500 caratteri)")
	}
	var (
		target *Target
		masker *masking.Masker
		src    *GRCSource
		text   string
		keys   []string
		wctx   string
	)
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		if target, masker, err = s.cardTarget(ctx, tx, FeatureGRC); err != nil {
			return err
		}
		if src, text, keys, err = s.grcSource(ctx, tx, actor, in.Source); err != nil {
			return err
		}
		wctx, err = wikiContext(ctx, tx, actor.MemberID, src.Title, keys)
		return err
	})
	if err != nil {
		return nil, err
	}
	kindName := map[string]string{DocPolicy: "policy", DocRunbook: "runbook"}[in.Kind]
	system := fmt.Sprintf(grcSystem, langName(lang)) + "\n\n" + fmt.Sprintf(grcDraftTask, kindName, grcDraftStructure[in.Kind])
	user := tools.Data("source", masker.Mask(text))
	if in.Hint != "" {
		user += "\n\n" + tools.Data("indicazioni della persona", masker.Mask(in.Hint))
	}
	if wctx != "" {
		user += "\n\n" + masker.Mask(wctx)
	}
	var specs []ToolSpec
	if target.Tools {
		// Con un modello che sa usare gli strumenti l'assistente cerca e legge il grafo, con i
		// permessi della persona (solo letture: la bozza non scrive niente).
		user += "\n\nPuoi usare gli strumenti di lettura (search, query, read, wiki) per trovare gli elementi da citare; poi scrivi la bozza."
		for _, t := range s.o.Tools.ReadOnly() {
			specs = append(specs, ToolSpec{Name: t.Name, Description: t.Description, Schema: t.Schema})
		}
	}
	out := &GRCDraftResult{Kind: in.Kind, Source: *src, Refs: []tools.Ref{}, Tools: []string{}}
	out.Title = map[string]string{DocPolicy: "Policy: ", DocRunbook: "Runbook: "}[in.Kind] + clip.Runes(src.Title, 180)
	meta := CallMeta{TenantID: tenantID, Actor: actor}
	if src.Kind != "requirement" {
		meta.ElementIDs = []string{src.ID}
	}
	loop := &grcDraftLoop{target: target, masker: masker, system: system, specs: specs, meta: meta, lang: lang,
		env: tools.Env{TenantID: tenantID, Actor: actor}, msgs: []Message{{Role: RoleUser, Text: user}}}
	final, err := s.runGRCDraftLoop(ctx, loop, out)
	if err != nil {
		return nil, err
	}
	out.Text = clip.Runes(final, 40000)
	err = s.grcDraftRefs(ctx, tenantID, actor, out)
	return out, err
}

// grcDraftLoop è lo stato dei giri con il modello per la bozza GRC.
type grcDraftLoop struct {
	target *Target
	masker *masking.Masker
	system string
	specs  []ToolSpec
	meta   CallMeta
	lang   string
	env    tools.Env
	msgs   []Message
}

// runGRCDraftLoop alterna modello e letture finché c'è il testo della bozza; registra in out gli strumenti usati.
func (s *Service) runGRCDraftLoop(ctx context.Context, l *grcDraftLoop, out *GRCDraftResult) (string, error) {
	for step := 0; ; step++ {
		req := Request{System: l.system, Messages: l.msgs, Tools: l.specs, MaxTokens: 6000}
		if step == grcDraftSteps-1 {
			req.Tools = nil
		}
		resp, err := s.Call(ctx, l.target, req, l.meta)
		if err != nil {
			return "", err
		}
		if resp.Stop == StopRefusal {
			return refusalText(l.lang), nil
		}
		l.msgs = append(l.msgs, resp.Message)
		if len(resp.Message.ToolCalls) == 0 || req.Tools == nil {
			return l.masker.Unmask(strings.TrimSpace(resp.Message.Text)), nil
		}
		results := make([]ToolResult, 0, len(resp.Message.ToolCalls))
		for _, call := range resp.Message.ToolCalls {
			input := json.RawMessage(l.masker.Unmask(string(call.Input)))
			var content string
			var isErr bool
			if t, ok := s.o.Tools.Get(call.Name); !ok || t.Write {
				content, isErr = "strumento non disponibile per le bozze: si leggono solo i dati", true
			} else if res, err := s.o.Tools.Prepare(ctx, l.env, call.Name, input); err != nil {
				content, isErr = toolError(err), true
			} else {
				content = res.Text
				out.Tools = appendOnce(out.Tools, call.Name)
			}
			results = append(results, ToolResult{CallID: call.ID, Content: l.masker.Mask(content), IsError: isErr})
		}
		l.msgs = append(l.msgs, Message{Role: RoleUser, ToolResults: results})
	}
}

// grcDraftRefs trasforma in link le chiavi citate nella bozza, solo se esistono e la persona le vede.
func (s *Service) grcDraftRefs(ctx context.Context, tenantID string, actor engine.Actor, out *GRCDraftResult) error {
	return s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		seen := map[string]bool{}
		for _, k := range grcKeyRe.FindAllString(out.Text, -1) {
			if seen[k] || len(seen) >= 60 {
				continue
			}
			seen[k] = true
			el, err := s.o.Tools.Engine.Get(ctx, tx, actor, k)
			if err != nil {
				if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
					out.Unverified++
					continue
				}
				return err
			}
			out.Refs = append(out.Refs, tools.Ref{ID: el.ID, Key: el.Key, Title: el.Title, Type: el.TypeKey})
		}
		var err error
		out.Status, err = s.StatusFor(ctx, tx)
		return err
	})
}

// GRCDraftSave salva la bozza rivista come documento controllato di Knowledge in fase «Bozza»,
// nello spazio scelto e con i permessi della persona: mai approvato in automatico (lo approvano
// revisori e approvatori con il processo del documento). Se la fonte è un elemento, la pagina lo
// «documenta».
type GRCDraftSave struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Space  string `json:"space"`
}

// GRCSaved è la pagina creata.
type GRCSaved struct {
	Key        string `json:"key"`
	Title      string `json:"title"`
	Space      string `json:"space"`
	State      string `json:"state"`
	Controlled bool   `json:"controlled"`
	Linked     bool   `json:"linked"`
}

// GRCSaveDraft salva la bozza (vedi GRCDraftSave).
func (s *Service) GRCSaveDraft(ctx context.Context, tenantID string, actor engine.Actor, in GRCDraftSave) (*GRCSaved, error) {
	if err := s.grcReady(actor); err != nil {
		return nil, err
	}
	if s.o.GRC.KB == nil {
		return nil, ErrForbidden
	}
	if in.Kind != DocPolicy && in.Kind != DocRunbook {
		return nil, invalid("kind", "ai.grc_kind_invalid", "tipo di documento sconosciuto: policy o runbook")
	}
	in.Title, in.Text, in.Space = strings.TrimSpace(in.Title), strings.TrimSpace(in.Text), strings.TrimSpace(in.Space)
	if in.Text == "" {
		return nil, invalid("text", "ai.draft_empty", "la bozza è vuota")
	}
	if in.Space == "" {
		return nil, invalid("space", "wiki.space_required", "scegli lo spazio Knowledge")
	}
	var out *GRCSaved
	var srcID string
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{Member: actor.MemberID}, func(tx pgx.Tx) error {
		kb := s.o.GRC.KB
		ci := knowledge.CreateInput{Title: in.Title, Template: in.Kind, Body: in.Text, Note: "Bozza preparata con l'assistente e rivista"}
		pv, err := kb.CreatePage(ctx, tx, actor, in.Space, ci)
		var ve *engine.ValidationError
		if errors.As(err, &ve) && ve.Field == "template" {
			// Lo spazio non ha il modello: pagina senza modello, poi documento controllato.
			ci.Template = ""
			pv, err = kb.CreatePage(ctx, tx, actor, in.Space, ci)
		}
		if err != nil {
			return err
		}
		if !pv.Page.Controlled {
			if pv, err = kb.SetControl(ctx, tx, actor, pv.Page.ID, knowledge.ControlInput{Controlled: true}); err != nil {
				return err
			}
		}
		out = &GRCSaved{Key: pv.Page.Key, Title: pv.Page.Title, Space: pv.Page.SpaceKey, State: pv.Page.State, Controlled: pv.Page.Controlled}
		if src := strings.TrimSpace(in.Source); src != "" && !strings.HasPrefix(src, "req:") {
			if el, err := s.o.Tools.Engine.Get(ctx, tx, actor, src); err == nil {
				srcID = el.ID
				if _, err := kb.Link(ctx, tx, actor, pv.Page.ID, el.ID); err != nil && !errors.Is(err, engine.ErrForbidden) {
					return err
				} else if err == nil {
					out.Linked = true
				}
			}
		}
		return audit.AppendPayload(ctx, tx, audit.Event{Action: "ai.grc.draft.save", EntityType: "element", EntityID: pv.Page.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			grcDraftAudit{Kind: in.Kind, Source: in.Source, Space: out.Space})
	})
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if srcID != "" {
		ids = append(ids, srcID)
	}
	s.record(ctx, tenantID, callRecord{MemberID: actor.MemberID, Feature: FeatureGRC, Kind: "regia", Model: "proposal:save_" + in.Kind,
		Outcome: "accepted_by_user", ElementIDs: ids})
	return out, nil
}
