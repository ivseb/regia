package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"regia/internal/ai"
	"regia/internal/ai/tools"
	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

// Proposte dal client MCP (ondata E): leggi_proposte legge le proposte aperte della persona su
// una story, un epic o una richiesta; proponi_casi_di_test, proponi_story e proponi_impatti
// registrano le proposte scritte dal modello del client, con i controlli delle funzioni A, C e D
// (internal/ai/mcpproposals.go). Non creano niente: la persona decide nell'interfaccia. Permessi
// come le API corrispondenti:
//   - casi di test: modulo «testing» acceso; per proporre il permesso di scrivere i casi;
//   - story: modulo «work» acceso e il permesso di creare elementi di lavoro (element.write);
//   - impatti: demand e architettura accesi e il permesso di creare gli impatti della richiesta
//     (quello dell'analisi tecnica).
//
// Gli strumenti che propongono non ci sono per i token di sola lettura. Ogni chiamata finisce nel
// registro come le altre (funzione «mcp», fornitore «client», nessun costo).

// proposalKind è la funzione delle proposte di un tipo di elemento.
type proposalKind struct {
	feature string
	modules []string
	label   string
}

var kinds = map[string]proposalKind{
	"story":            {feature: ai.FeatureTestCases, modules: []string{"testing"}, label: "casi di test"},
	"epic":             {feature: ai.FeatureStories, modules: []string{"work"}, label: "story"},
	"business_request": {feature: ai.FeatureImpacts, modules: []string{"demand", "architecture"}, label: "impatti"},
}

var moduleNames = map[string]string{"testing": "Gestione dei test", "work": "Work e delivery", "demand": "Demand e portafoglio", "architecture": "Architettura"}

func inputErr(format string, a ...any) error {
	return &tools.InputError{Msg: fmt.Sprintf(format, a...)}
}

// gate controlla moduli e permessi della funzione sull'elemento, come le API corrispondenti.
func (o Options) gate(ctx context.Context, env tools.Env, k proposalKind, ref string, propose bool) error {
	if o.ModulesOff != nil {
		off, err := o.ModulesOff(ctx, env.TenantID)
		if err != nil {
			return err
		}
		for _, m := range k.modules {
			if off[m] {
				return inputErr("il modulo «%s» è spento in questa organizzazione: niente proposte di %s", moduleNames[m], k.label)
			}
		}
	}
	switch k.feature {
	case ai.FeatureTestCases:
		if propose && !env.Actor.Has(rbac.TestingWrite) {
			return inputErr("non hai il permesso di scrivere casi di test: non puoi proporli")
		}
	case ai.FeatureStories:
		if !env.Actor.Has("element.write") {
			return inputErr("non hai il permesso di creare elementi di lavoro: non puoi vedere né proporre story")
		}
	case ai.FeatureImpacts:
		arch := o.AI.Tools().Arch
		if arch == nil {
			return inputErr("l'architettura non è disponibile: niente proposte di impatti")
		}
		var can bool
		err := o.DB.InTenant(ctx, env.TenantID, db.TenantOpts{ReadOnly: true, Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
			an, err := arch.Analysis(ctx, tx, env.Actor, ref)
			if err == nil {
				can = an.CanEdit
			}
			return err
		})
		if err != nil {
			return err
		}
		if !can {
			return inputErr("non puoi creare impatti su questa richiesta: non puoi vedere né proporre impatti")
		}
	}
	return nil
}

// addProposalTools registra gli strumenti delle proposte (quelli che propongono solo se il token scrive).
func (o Options) addProposalTools(srv *mcp.Server, base string, env tools.Env, readOnly bool) {
	for _, sp := range tools.ProposalSpecs() {
		if sp.Write && readOnly {
			continue
		}
		ann := &mcp.ToolAnnotations{Title: sp.Name, ReadOnlyHint: !sp.Write, OpenWorldHint: ptr(false)}
		if sp.Write {
			// Registra una proposta da decidere: niente da distruggere.
			ann.DestructiveHint = ptr(false)
		}
		var h mcp.ToolHandler
		switch sp.Name {
		case tools.ToolReadProposals:
			h = o.readProposalsHandler(base, env)
		case tools.ToolProposeTestCases:
			h = o.proposeHandler(base, env, sp.Name, "story", "casi", "story", o.AI.ProposeTestCasesMCP)
		case tools.ToolProposeStories:
			h = o.proposeHandler(base, env, sp.Name, "epic", "story", "epic", o.AI.ProposeStoriesMCP)
		case tools.ToolProposeImpacts:
			h = o.proposeHandler(base, env, sp.Name, "richiesta", "impatti", "business_request", o.AI.ProposeImpactsMCP)
		default:
			continue
		}
		srv.AddTool(&mcp.Tool{Name: sp.Name, Description: sp.Description, InputSchema: sp.Schema, Annotations: ann}, h)
	}
}

// toolErr è il testo di un errore per il modello (input sbagliato, elemento non visibile, permesso).
func toolErr(err error) string {
	var ae *ai.Error
	if errors.As(err, &ae) {
		return ae.Msg
	}
	return ai.ToolError(err)
}

func (o Options) record(ctx context.Context, env tools.Env, tool string, in []byte, start time.Time, ids []string, err error) {
	call := ai.MCPCall{TenantID: env.TenantID, MemberID: env.Actor.MemberID, Tool: tool, Input: in, Duration: time.Since(start), ElementIDs: ids, Outcome: "ok"}
	if err != nil {
		call.Outcome, call.ErrorCode = "error", errCode(err)
		var ae *ai.Error
		if errors.As(err, &ae) {
			call.ErrorCode = "input"
		}
		if call.ErrorCode == "error" {
			o.Log.Warn("server MCP: strumento", "strumento", tool, "errore", err)
		}
	}
	o.AI.RecordMCP(ctx, call)
}

// elementKind legge l'elemento con i permessi della persona e trova la funzione delle sue proposte.
func (o Options) elementKind(ctx context.Context, env tools.Env, ref string) (*engine.Element, proposalKind, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, proposalKind{}, inputErr("serve la chiave dell'elemento")
	}
	var el *engine.Element
	err := o.DB.InTenant(ctx, env.TenantID, db.TenantOpts{ReadOnly: true, Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
		var err error
		el, err = o.AI.Tools().Engine.Get(ctx, tx, env.Actor, ref)
		return err
	})
	if err != nil {
		return nil, proposalKind{}, err
	}
	k, ok := kinds[el.TypeKey]
	if !ok {
		return nil, proposalKind{}, inputErr("%s è un %s: le proposte ci sono per le story (casi di test), gli epic (story) e le richieste (impatti)", el.Key, el.TypeName)
	}
	return el, k, nil
}

func (o Options) readProposalsHandler(base string, env tools.Env) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := time.Now()
		var in struct {
			Element string `json:"elemento"`
		}
		_ = json.Unmarshal(req.Params.Arguments, &in)
		el, k, err := o.elementKind(ctx, env, in.Element)
		if err == nil {
			err = o.gate(ctx, env, k, el.ID, false)
		}
		var b strings.Builder
		n := 0
		if err == nil {
			err = o.DB.InTenant(ctx, env.TenantID, db.TenantOpts{ReadOnly: true, Member: env.Actor.MemberID}, func(tx pgx.Tx) error {
				var err error
				n, err = o.writeProposals(ctx, tx, env, k, el, &b)
				return err
			})
		}
		var ids []string
		if el != nil {
			ids = []string{el.ID}
		}
		o.record(ctx, env, tools.ToolReadProposals, req.Params.Arguments, start, ids, err)
		if err != nil {
			return text(toolErr(err), true), nil
		}
		head := fmt.Sprintf("%s «%s»: %d proposte di %s da decidere\n", el.Key, el.Title, n, k.label)
		ls := links(base, []tools.Ref{{ID: el.ID, Key: el.Key, Title: el.Title, Type: el.TypeKey}})
		out := text(tools.Data("proposte di "+el.Key, strings.TrimSpace(head+b.String()))+linkText(ls), false)
		out.StructuredContent = map[string]any{"elemento": el.Key, "funzione": k.feature, "proposte": n, "elementi": ls}
		return out, nil
	}
}

func originText(o string) string {
	if o == ai.OriginMCP {
		return "assistente"
	}
	return "Regia"
}

// writeProposals scrive le proposte aperte della persona sull'elemento; restituisce quante sono.
func (o Options) writeProposals(ctx context.Context, tx pgx.Tx, env tools.Env, k proposalKind, el *engine.Element, b *strings.Builder) (int, error) {
	switch k.feature {
	case ai.FeatureTestCases:
		r, err := o.AI.OpenTestCases(ctx, tx, env.Actor, el.ID)
		if err != nil {
			return 0, err
		}
		for i, p := range r.Proposals {
			fmt.Fprintf(b, "\n%d. %s · origine: %s · confidenza: %s\n", i+1, p.Title, originText(p.Origin), p.Confidence)
			if p.Preconditions != "" {
				fmt.Fprintf(b, "   precondizioni: %s\n", p.Preconditions)
			}
			for j, st := range p.Steps {
				fmt.Fprintf(b, "   passo %d: %s → %s", j+1, st.Action, st.Expected)
				if st.Data != "" {
					fmt.Fprintf(b, " (dati: %s)", st.Data)
				}
				b.WriteString("\n")
			}
			if p.Reason != "" {
				fmt.Fprintf(b, "   motivo: %s\n", p.Reason)
			}
		}
		return len(r.Proposals), nil
	case ai.FeatureStories:
		r, err := o.AI.OpenStories(ctx, tx, env.Actor, el.ID)
		if err != nil {
			return 0, err
		}
		for i, p := range r.Proposals {
			fmt.Fprintf(b, "\n%d. %s · origine: %s · confidenza: %s", i+1, p.Title, originText(p.Origin), p.Confidence)
			if p.Points != nil {
				fmt.Fprintf(b, " · punti: %g", *p.Points)
			}
			b.WriteString("\n")
			if p.Description != "" {
				fmt.Fprintf(b, "   %s\n", p.Description)
			}
			fmt.Fprintf(b, "   criteri:\n   %s\n", strings.ReplaceAll(p.Criteria, "\n", "\n   "))
			if p.Reason != "" {
				fmt.Fprintf(b, "   motivo: %s\n", p.Reason)
			}
		}
		return len(r.Proposals), nil
	default:
		r, err := o.AI.OpenImpacts(ctx, tx, env.Actor, el.ID)
		if err != nil {
			return 0, err
		}
		for i, p := range r.Proposals {
			fmt.Fprintf(b, "\n%d. %s %s · intervento: %s · origine: %s · confidenza: %s\n", i+1, p.ApplicationKey, p.Application, p.ChangeKind, originText(p.Origin), p.Confidence)
			var src []string
			for _, s := range p.Sources {
				if s.Detail != "" {
					src = append(src, s.Kind+" ("+s.Detail+")")
				} else {
					src = append(src, s.Kind)
				}
			}
			if len(src) > 0 {
				fmt.Fprintf(b, "   fonti: %s\n", strings.Join(src, ", "))
			}
			if p.Reason != "" {
				fmt.Fprintf(b, "   motivo: %s\n", p.Reason)
			}
		}
		return len(r.Proposals), nil
	}
}

type proposeFunc func(ctx context.Context, tenantID string, actor engine.Actor, ref string, items json.RawMessage, replace bool) (*ai.MCPProposals, error)

// proposeHandler registra le proposte scritte dal client: elemento del tipo giusto, moduli e
// permessi come l'API, poi i controlli della funzione nel livello AI.
func (o Options) proposeHandler(base string, env tools.Env, tool, refKey, itemsKey, typeKey string, propose proposeFunc) mcp.ToolHandler {
	k := kinds[typeKey]
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := time.Now()
		var in map[string]json.RawMessage
		_ = json.Unmarshal(req.Params.Arguments, &in)
		var ref string
		_ = json.Unmarshal(in[refKey], &ref)
		var replace bool
		_ = json.Unmarshal(in["sostituisci"], &replace)
		var res *ai.MCPProposals
		el, got, err := o.elementKind(ctx, env, ref)
		if err == nil && got.feature != k.feature {
			err = inputErr("%s è un %s: %s vuole %s", el.Key, el.TypeName, tool, map[string]string{"story": "una story", "epic": "un epic", "business_request": "una richiesta"}[typeKey])
		}
		if err == nil {
			err = o.gate(ctx, env, k, el.ID, true)
		}
		if err == nil {
			res, err = propose(ctx, env.TenantID, env.Actor, el.ID, in[itemsKey], replace)
		}
		var ids []string
		if res != nil {
			ids = res.ElementIDs
		} else if el != nil {
			ids = []string{el.ID}
		}
		o.record(ctx, env, tool, req.Params.Arguments, start, ids, err)
		if err != nil {
			return text(toolErr(err), true), nil
		}
		if len(res.Saved) > 0 && o.Changed != nil {
			// La scheda aperta della persona si aggiorna e mostra le proposte.
			o.Changed(env.TenantID, env.Actor.MemberID)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s: %d proposte di %s registrate, NON ancora create. La persona le decide nella scheda di %s in Regia (crea, cambia o scarta).", res.Element, len(res.Saved), k.label, res.Element)
		if res.Replaced > 0 {
			fmt.Fprintf(&b, " Superate %d proposte aperte precedenti dell'assistente.", res.Replaced)
		}
		fmt.Fprintf(&b, " Aperte dall'assistente per %s: %d su %d.", res.Element, res.Open, res.Limit)
		for _, s := range res.Saved {
			fmt.Fprintf(&b, "\n- registrata: %s", s.Title)
		}
		for _, s := range res.Skipped {
			title := s.Title
			if title == "" {
				title = "(senza titolo)"
			}
			fmt.Fprintf(&b, "\n- scartata la voce %d «%s»: %s", s.Item, title, s.Reason)
		}
		ls := links(base, []tools.Ref{{ID: el.ID, Key: el.Key, Title: el.Title, Type: el.TypeKey}})
		out := text(b.String()+linkText(ls), false)
		saved := []map[string]any{}
		for _, s := range res.Saved {
			saved = append(saved, map[string]any{"id": s.ID, "titolo": s.Title})
		}
		skipped := []map[string]any{}
		for _, s := range res.Skipped {
			skipped = append(skipped, map[string]any{"voce": s.Item, "titolo": s.Title, "motivo": s.Reason})
		}
		out.StructuredContent = map[string]any{"elemento": res.Element, "funzione": res.Feature, "registrate": saved, "scartate": skipped,
			"superate": res.Replaced, "aperte": res.Open, "limite": res.Limit, "elementi": ls}
		return out, nil
	}
}
