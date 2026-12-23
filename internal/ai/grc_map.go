package ai

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai/internal/aisql"
	"regia/internal/ai/masking"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/modules/grc"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// GRCMapInput chiede le proposte: dall'evidenza (Evidence) o dal controllo (Control).
type GRCMapInput struct {
	Evidence string `json:"evidence,omitempty"`
	Control  string `json:"control,omitempty"`
}

// GRCProposal è un collegamento proposto, da accettare o scartare.
type GRCProposal struct {
	Evidence tools.Ref `json:"evidence"`
	Control  tools.Ref `json:"control"`
	// Coverage: full | partial.
	Coverage     string   `json:"coverage"`
	Reason       string   `json:"reason"`
	Requirements []string `json:"requirements"`
	EvidenceKind string   `json:"evidence_kind,omitempty"`
	EvidenceStat string   `json:"evidence_status,omitempty"`
	// CanAccept: la persona può collegare (grc.admin o responsabile del controllo).
	CanAccept bool `json:"can_accept"`
}

// GRCMissing è ciò che manca al controllo.
type GRCMissing struct {
	Text        string `json:"text"`
	Requirement string `json:"requirement,omitempty"`
	Scope       string `json:"scope,omitempty"`
	// Source: regia (perimetri senza evidenza valida) o modello.
	Source string `json:"source"`
}

// GRCMapResult sono le proposte.
type GRCMapResult struct {
	Mode       string        `json:"mode"` // evidence | control
	Subject    tools.Ref     `json:"subject"`
	Proposals  []GRCProposal `json:"proposals"`
	Missing    []GRCMissing  `json:"missing"`
	Candidates int           `json:"candidates"`
	Unverified int           `json:"unverified,omitempty"`
	Text       string        `json:"text,omitempty"`
	Status     Status        `json:"status"`
}

type mapCandidate struct {
	ref                tools.Ref
	text               string
	reqs               []string
	kind, status       string
	score              int
	canAccept          bool
	requirementsTitles []string
}

const grcMapEvidenceTask = GRCMapMarker + `. Ricevi un'evidenza (fra <data source="evidence">) e i controlli dell'organizzazione con i requisiti che coprono (fra <data source="candidate_controls">). Indica i controlli che questa evidenza dimostra davvero, cioè che un auditor accetterebbe come prova del controllo, con:
- il motivo in una o due frasi, legato al contenuto dell'evidenza;
- il grado di copertura: «full» se l'evidenza dimostra il controllo da sola, «partial» se ne dimostra solo una parte (dì quale).
Non proporre controlli solo vicini di argomento. Se nessun controllo è dimostrato, l'elenco è vuoto. Al massimo 8 voci.

Rispondi solo con un oggetto JSON, senza altro testo:
{"controls":[{"control":"GRC-3","coverage":"full","reason":"…"}]}`

const grcMapControlTask = GRCMapMarker + `. Ricevi un controllo con i requisiti che copre e i perimetri senza evidenza valida (fra <data source="control">) e le evidenze esistenti non ancora collegate (fra <data source="candidate_evidence">). Indica:
- le evidenze che dimostrano questo controllo, con il motivo e il grado di copertura («full» o «partial»); non quelle solo vicine di argomento; al massimo 8;
- che cosa manca ancora per dimostrare il controllo (tipo di prova, periodo, perimetro), legato a un requisito coperto quando c'entra; al massimo 5 voci, ognuna in una frase.

Rispondi solo con un oggetto JSON, senza altro testo:
{"evidence":[{"evidence":"EVI-12","coverage":"partial","reason":"…"}],"missing":[{"text":"…","requirement":"dora:Art. 12"}]}`

// controlReqs legge i requisiti coperti dai controlli (riferimento e titolo).
func controlReqs(ctx context.Context, tx pgx.Tx, ids []string) (map[string][]string, map[string][]string, error) {
	rows, err := aisql.New(tx).ControlRequirements(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	refs, titles := map[string][]string{}, map[string][]string{}
	for _, r := range rows {
		refs[r.ControlID] = append(refs[r.ControlID], r.Ref)
		titles[r.ControlID] = append(titles[r.ControlID], r.Ref+" "+r.Title)
	}
	return refs, titles, nil
}

func bodies(ctx context.Context, tx pgx.Tx, ids []string) (map[string]string, error) {
	rows, err := aisql.New(tx).ElementBodies(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.BodyText
	}
	return out, nil
}

// GRCMap propone i collegamenti fra evidenze e controlli (funzione «grc»).
func (s *Service) GRCMap(ctx context.Context, tenantID string, actor engine.Actor, lang string, in GRCMapInput) (*GRCMapResult, error) {
	if err := s.grcReady(actor); err != nil {
		return nil, err
	}
	in.Evidence, in.Control = strings.TrimSpace(in.Evidence), strings.TrimSpace(in.Control)
	if (in.Evidence == "") == (in.Control == "") {
		return nil, invalid("evidence", "ai.grc_map_subject", "indica un'evidenza oppure un controllo")
	}
	st := &grcMapState{out: &GRCMapResult{Proposals: []GRCProposal{}, Missing: []GRCMissing{}}}
	if err := s.loadGRCMap(ctx, tenantID, actor, in, st); err != nil {
		return nil, err
	}
	out, masker, cands := st.out, st.masker, st.cands
	// I candidati più vicini per parole, al massimo 40 (controlli) o 30 (evidenze).
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	limit := 40
	if out.Mode == GRCModeControl {
		limit = 30
	}
	if len(cands) > limit {
		cands = cands[:limit]
	}
	out.Candidates = len(cands)
	if len(cands) == 0 && out.Mode == GRCModeEvidence {
		return s.grcMapDone(ctx, tenantID, out)
	}
	cb := grcCandidateList(cands, out.Mode)
	task, subjName, candName := grcMapEvidenceTask, "evidence", "candidate_controls"
	if out.Mode == GRCModeControl {
		task, subjName, candName = grcMapControlTask, "control", "candidate_evidence"
	}
	user := tools.Data(subjName, masker.Mask(st.subject)) + "\n\n" + tools.Data(candName, masker.Mask(cb))
	if st.wctx != "" {
		user += "\n\n" + masker.Mask(st.wctx)
	}
	ids := st.ids
	for _, c := range cands {
		ids = append(ids, c.ref.ID)
	}
	resp, err := s.Call(ctx, st.target, Request{System: fmt.Sprintf(grcSystem, langName(lang)) + "\n\n" + task,
		Messages: []Message{{Role: RoleUser, Text: user}}, MaxTokens: 2500}, CallMeta{TenantID: tenantID, Actor: actor, ElementIDs: ids[:min(len(ids), 50)]})
	if err != nil {
		return nil, err
	}
	text := masker.Unmask(resp.Message.Text)
	if resp.Stop == StopRefusal {
		out.Text = refusalText(lang)
		return s.grcMapDone(ctx, tenantID, out)
	}
	var parsed grcMapParsed
	if parseJSONObject(text, &parsed) != nil {
		out.Text = clip.Runes(strings.TrimSpace(text), 1000)
		return s.grcMapDone(ctx, tenantID, out)
	}
	applyGRCMapProposals(out, parsed, cands)
	if out.Mode == GRCModeControl {
		s.applyGRCMapMissing(ctx, tenantID, actor, st.ctrlID, parsed, out)
	}
	return s.grcMapDone(ctx, tenantID, out)
}

// grcMapState è ciò che la lettura iniziale della mappa GRC mette insieme prima di chiamare il modello.
type grcMapState struct {
	target  *Target
	masker  *masking.Masker
	out     *GRCMapResult
	cands   []*mapCandidate
	subject string
	ids     []string
	keys    []string
	ctrlID  string
	wctx    string
}

// loadGRCMap legge in sola lettura soggetto, candidati e wiki personale, con i permessi della persona.
func (s *Service) loadGRCMap(ctx context.Context, tenantID string, actor engine.Actor, in GRCMapInput, st *grcMapState) error {
	return s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		if st.target, st.masker, err = s.cardTarget(ctx, tx, FeatureGRC); err != nil {
			return err
		}
		if in.Evidence != "" {
			err = s.grcMapEvidenceSubject(ctx, tx, actor, in.Evidence, st)
		} else {
			err = s.grcMapControlSubject(ctx, tx, actor, in.Control, st)
		}
		if err != nil {
			return err
		}
		wkeys := st.keys
		for _, c := range st.cands {
			wkeys = append(wkeys, c.ref.Key)
		}
		st.wctx, err = wikiContext(ctx, tx, actor.MemberID, st.out.Subject.Title, wkeys[:min(len(wkeys), 20)])
		return err
	})
}

// grcMapEvidenceSubject legge l'evidenza e i controlli ancora non collegati come candidati.
func (s *Service) grcMapEvidenceSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, st *grcMapState) error {
	out := st.out
	g := s.o.GRC.GRC
	out.Mode = GRCModeEvidence
	ev, err := g.Evidence(ctx, tx, actor, ref)
	if err != nil {
		return grcErr(err)
	}
	out.Subject = tools.Ref{ID: ev.ID, Key: ev.Key, Title: ev.Title, Type: grc.EvidenceType}
	st.ids, st.keys = append(st.ids, ev.ID), append(st.keys, ev.Key)
	if st.subject, err = s.evidenceSubjectText(ctx, tx, actor, ev); err != nil {
		return err
	}
	list, err := g.Controls(ctx, tx, actor)
	if err != nil {
		return grcErr(err)
	}
	var cids []string
	for _, c := range list {
		if !slices.ContainsFunc(ev.Linked, func(l grc.LinkedControl) bool { return l.ID == c.ID }) {
			cids = append(cids, c.ID)
		}
	}
	reqs, titles, err := controlReqs(ctx, tx, cids)
	if err != nil {
		return err
	}
	texts, err := bodies(ctx, tx, cids)
	if err != nil {
		return err
	}
	sw := grcWords(st.subject)
	for _, c := range list {
		if !slices.Contains(cids, c.ID) {
			continue
		}
		mc := &mapCandidate{ref: tools.Ref{ID: c.ID, Key: c.Key, Title: c.Title, Type: grc.ControlType}, text: texts[c.ID], reqs: reqs[c.ID], requirementsTitles: titles[c.ID]}
		if mc.reqs == nil {
			mc.reqs = []string{}
		}
		mc.score = overlap(sw, grcWords(c.Title+" "+mc.text+" "+strings.Join(titles[c.ID], " ")))
		if mc.canAccept, err = g.CanLink(ctx, tx, actor, c.ID); err != nil {
			return err
		}
		st.cands = append(st.cands, mc)
	}
	return nil
}

// evidenceSubjectText descrive l'evidenza al modello: dati, allegati letti, nota, pagina Knowledge, controlli già collegati.
func (s *Service) evidenceSubjectText(ctx context.Context, tx pgx.Tx, actor engine.Actor, ev *grc.EvidenceView) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "chiave: %s\ntitolo: %s\ntipo: %s\nstato: %s\n", ev.Key, ev.Title, grc.KindNamesEvidence[ev.Kind], ev.Status)
	if ev.ValidUntil != nil {
		fmt.Fprintf(&b, "valida fino al: %s\n", ev.ValidUntil.Format(time.DateOnly))
	}
	if ev.URL != "" {
		fmt.Fprintf(&b, "link: %s\n", ev.URL)
	}
	if ev.Attachments > 0 {
		read, txt, err := s.attachmentTexts(ctx, tx, actor, ev.Key)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "allegati: %d, di cui letti %d (gli altri non hanno testo leggibile: immagini, scansioni, formati non supportati)\n", ev.Attachments, read)
		b.WriteString(txt)
	}
	if strings.TrimSpace(ev.Note) != "" {
		fmt.Fprintf(&b, "nota:\n%s\n", clip.Runes(strings.TrimSpace(ev.Note), 4000))
	}
	if ev.Page != nil {
		// La pagina Knowledge dell'evidenza, se la persona la legge.
		if pg, err := s.o.Tools.Engine.Get(ctx, tx, actor, ev.Page.Key); err == nil {
			fmt.Fprintf(&b, "pagina Knowledge %s «%s»:\n%s\n", pg.Key, pg.Title, clip.Runes(strings.TrimSpace(pg.BodyText), 6000))
		} else if !errors.Is(err, engine.ErrNotFound) && !errors.Is(err, engine.ErrForbidden) {
			return "", err
		}
	}
	if len(ev.Linked) > 0 {
		var l []string
		for _, c := range ev.Linked {
			l = append(l, c.Key+" "+c.Title)
		}
		fmt.Fprintf(&b, "già collegata a: %s\n", strings.Join(l, "; "))
	}
	return b.String(), nil
}

// grcMapControlSubject legge il controllo e le evidenze ancora non collegate come candidati.
func (s *Service) grcMapControlSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, st *grcMapState) error {
	out := st.out
	g := s.o.GRC.GRC
	out.Mode = GRCModeControl
	cv, err := g.Control(ctx, tx, actor, ref)
	if err != nil {
		return grcErr(err)
	}
	st.ctrlID = cv.ID
	out.Subject = tools.Ref{ID: cv.ID, Key: cv.Key, Title: cv.Title, Type: grc.ControlType}
	st.ids, st.keys = append(st.ids, cv.ID), append(st.keys, cv.Key)
	canLink, err := g.CanLink(ctx, tx, actor, cv.ID)
	if err != nil {
		return err
	}
	st.subject = controlSubjectText(cv, out)
	list, err := g.EvidenceList(ctx, tx, actor, "")
	if err != nil {
		return grcErr(err)
	}
	var eids []string
	for _, e := range list {
		if e.Derived || e.Kind == grc.CollectorVerification || e.Status == "rejected" || e.Status == "revoked" ||
			slices.ContainsFunc(cv.Evidence, func(x grc.EvidenceRef) bool { return x.ID == e.ID }) || slices.Contains(eids, e.ID) {
			continue
		}
		eids = append(eids, e.ID)
	}
	texts, err := bodies(ctx, tx, eids)
	if err != nil {
		return err
	}
	sw := grcWords(st.subject)
	for _, e := range list {
		if !slices.Contains(eids, e.ID) || slices.ContainsFunc(st.cands, func(c *mapCandidate) bool { return c.ref.ID == e.ID }) {
			continue
		}
		mc := &mapCandidate{ref: tools.Ref{ID: e.ID, Key: e.Key, Title: e.Title, Type: grc.EvidenceType}, text: texts[e.ID], kind: e.Kind, status: e.Status, canAccept: canLink, reqs: []string{}}
		mc.score = overlap(sw, grcWords(e.Title+" "+mc.text))
		st.cands = append(st.cands, mc)
	}
	return nil
}

// controlSubjectText descrive il controllo al modello e registra in out le mancanze che Regia trova da sé.
func controlSubjectText(cv *grc.ControlView, out *GRCMapResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "chiave: %s\ntitolo: %s\nfrequenza: %s\ntipo: %s\nautomazione: %s\n", cv.Key, cv.Title, cv.Frequency, cv.Kind, cv.Automation)
	if strings.TrimSpace(cv.Text) != "" {
		fmt.Fprintf(&b, "descrizione:\n%s\n", clip.Runes(strings.TrimSpace(cv.Text), 4000))
	}
	b.WriteString("requisiti coperti:\n")
	for _, r := range cv.Mapped {
		fmt.Fprintf(&b, "- %s · %s (%s)\n", r.Ref, clip.Runes(r.Title, 200), r.Coverage)
	}
	if len(cv.Mapped) == 0 {
		b.WriteString("- nessuno\n")
	}
	b.WriteString("evidenze già collegate:\n")
	for _, e := range cv.Evidence {
		fmt.Fprintf(&b, "- %s · %s · %s\n", e.Key, clip.Runes(e.Title, 200), e.Status)
	}
	if len(cv.Evidence) == 0 {
		b.WriteString("- nessuna\n")
	}
	b.WriteString("perimetri in cui serve un'evidenza valida e manca o scade:\n")
	gaps := 0
	for _, n := range cv.Needs {
		if n.Status == "ok" {
			continue
		}
		gaps++
		name := n.Scope.Name
		if name == "" {
			name = "tutta l'organizzazione"
		}
		text := fmt.Sprintf("Nel perimetro «%s» manca un'evidenza valida (%s).", name, strings.Join(n.Requirements, ", "))
		if n.Status == "expiring" {
			text = fmt.Sprintf("Nel perimetro «%s» l'evidenza scade presto (%s).", name, strings.Join(n.Requirements, ", "))
		}
		out.Missing = append(out.Missing, GRCMissing{Text: text, Scope: name, Source: "regia"})
		fmt.Fprintf(&b, "- %s\n", text)
	}
	if gaps == 0 && !slices.ContainsFunc(cv.Evidence, func(e grc.EvidenceRef) bool { return e.Status == "valid" || e.Status == "expiring" }) {
		gaps++
		text := "Il controllo non ha ancora un'evidenza valida: quelle collegate sono in bozza, scadute o mancano."
		out.Missing = append(out.Missing, GRCMissing{Text: text, Source: "regia"})
		fmt.Fprintf(&b, "- %s\n", text)
	}
	if gaps == 0 {
		b.WriteString("- nessuno\n")
	}
	return b.String()
}

// grcCandidateList elenca i candidati (già ordinati e ridotti) come testo per il modello.
func grcCandidateList(cands []*mapCandidate, mode string) string {
	var cb strings.Builder
	for _, c := range cands {
		if mode == GRCModeEvidence {
			fmt.Fprintf(&cb, "- %s · %s · requisiti: %s\n", c.ref.Key, clip.Runes(c.ref.Title, 200), strings.Join(c.requirementsTitles, "; "))
			if t := strings.TrimSpace(c.text); t != "" {
				fmt.Fprintf(&cb, "  %s\n", clip.Runes(strings.ReplaceAll(t, "\n", " "), 300))
			}
		} else {
			fmt.Fprintf(&cb, "- %s · %s · %s · %s\n", c.ref.Key, clip.Runes(c.ref.Title, 200), grc.KindNamesEvidence[c.kind], c.status)
			if t := strings.TrimSpace(c.text); t != "" {
				fmt.Fprintf(&cb, "  %s\n", clip.Runes(strings.ReplaceAll(t, "\n", " "), 300))
			}
		}
	}
	if cb.Len() == 0 {
		cb.WriteString("nessuna\n")
	}
	return cb.String()
}

// grcMapParsed è la risposta JSON del modello alla mappa GRC.
type grcMapParsed struct {
	Controls []struct {
		Key      string `json:"control"`
		Coverage string `json:"coverage"`
		Reason   string `json:"reason"`
	} `json:"controls"`
	Evidence []struct {
		Key      string `json:"evidence"`
		Coverage string `json:"coverage"`
		Reason   string `json:"reason"`
	} `json:"evidence"`
	Missing []struct {
		Text        string `json:"text"`
		Requirement string `json:"requirement"`
	} `json:"missing"`
}

// applyGRCMapProposals tiene solo le proposte che citano candidati veri, senza doppioni e al massimo 8.
func applyGRCMapProposals(out *GRCMapResult, parsed grcMapParsed, cands []*mapCandidate) {
	find := func(key string) *mapCandidate {
		for _, c := range cands {
			if strings.EqualFold(c.ref.Key, strings.TrimSpace(key)) {
				return c
			}
		}
		return nil
	}
	add := func(key, coverage, reason string) {
		c := find(key)
		if c == nil || len(out.Proposals) >= 8 || slices.ContainsFunc(out.Proposals, func(p GRCProposal) bool {
			return p.Control.ID == c.ref.ID || p.Evidence.ID == c.ref.ID
		}) {
			out.Unverified++
			return
		}
		p := GRCProposal{Coverage: coverageOf(coverage), Reason: clip.Runes(strings.TrimSpace(reason), 500), Requirements: c.reqs, CanAccept: c.canAccept}
		if out.Mode == GRCModeEvidence {
			p.Evidence, p.Control = out.Subject, c.ref
		} else {
			p.Evidence, p.Control, p.EvidenceKind, p.EvidenceStat = c.ref, out.Subject, c.kind, c.status
		}
		out.Proposals = append(out.Proposals, p)
	}
	for _, c := range parsed.Controls {
		if out.Mode == GRCModeEvidence {
			add(c.Key, c.Coverage, c.Reason)
		}
	}
	for _, e := range parsed.Evidence {
		if out.Mode == GRCModeControl {
			add(e.Key, e.Coverage, e.Reason)
		}
	}
}

// applyGRCMapMissing aggiunge le voci «manca» del modello, legando il requisito solo se il controllo lo copre.
func (s *Service) applyGRCMapMissing(ctx context.Context, tenantID string, actor engine.Actor, ctrlID string, parsed grcMapParsed, out *GRCMapResult) {
	var reqs []string
	_ = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		r, _, err := controlReqs(ctx, tx, []string{ctrlID})
		reqs = r[ctrlID]
		return err
	})
	for i, m := range parsed.Missing {
		if i >= 5 || strings.TrimSpace(m.Text) == "" {
			continue
		}
		g := GRCMissing{Text: clip.Runes(strings.TrimSpace(m.Text), 400), Source: "model"}
		if r := strings.TrimSpace(m.Requirement); r != "" {
			if j := slices.IndexFunc(reqs, func(x string) bool { return strings.EqualFold(x, r) }); j >= 0 {
				g.Requirement = reqs[j]
			} else {
				out.Unverified++
			}
		}
		out.Missing = append(out.Missing, g)
	}
}

func (s *Service) grcMapDone(ctx context.Context, tenantID string, out *GRCMapResult) (*GRCMapResult, error) {
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out.Status, err = s.StatusFor(ctx, tx)
		return err
	})
	return out, err
}

// GRCDecision è la decisione della persona su una proposta di collegamento.
type GRCDecision struct {
	Evidence string `json:"evidence"`
	Control  string `json:"control"`
	Coverage string `json:"coverage"`
	Reason   string `json:"reason"`
	Accept   bool   `json:"accept"`
}

// GRCDecide applica (o scarta) una proposta di collegamento: solo il clic della persona collega,
// con i suoi permessi (grc.admin o responsabile del controllo). Nel registro delle chiamate resta
// la decisione (accepted_by_user o rejected_by_user, funzione «grc»).
func (s *Service) GRCDecide(ctx context.Context, tenantID string, actor engine.Actor, in GRCDecision) (*grc.LinkResult, error) {
	if err := s.grcReady(actor); err != nil {
		return nil, err
	}
	var res *grc.LinkResult
	var ids []string
	if !in.Accept {
		_ = s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
			for _, k := range []string{in.Evidence, in.Control} {
				if el, err := s.o.Tools.Engine.Get(ctx, tx, actor, strings.TrimSpace(k)); err == nil {
					ids = append(ids, el.ID)
				}
			}
			return nil
		})
		s.record(ctx, tenantID, callRecord{MemberID: actor.MemberID, Feature: FeatureGRC, Kind: "regia", Model: "proposal:link_evidence",
			Outcome: "rejected_by_user", ElementIDs: ids})
		return &grc.LinkResult{EvidenceKey: in.Evidence, ControlKey: in.Control}, nil
	}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{Member: actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		res, err = s.o.GRC.GRC.LinkEvidence(ctx, tx, actor, grc.LinkInput{Evidence: in.Evidence, Control: in.Control,
			Coverage: coverageOf(in.Coverage), Note: clip.Runes(strings.TrimSpace(in.Reason), 2000), Via: "ai"})
		if err != nil {
			return err
		}
		for _, k := range []string{res.EvidenceKey, res.ControlKey} {
			if el, err := s.o.Tools.Engine.Get(ctx, tx, actor, k); err == nil {
				ids = append(ids, el.ID)
			}
		}
		return nil
	})
	outcome := "accepted_by_user"
	if err != nil {
		outcome = "error"
	}
	s.record(ctx, tenantID, callRecord{MemberID: actor.MemberID, Feature: FeatureGRC, Kind: "regia", Model: "proposal:link_evidence",
		Outcome: outcome, ElementIDs: ids})
	return res, err
}
