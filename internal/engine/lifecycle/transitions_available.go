package lifecycle

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/facts"
	"regia/internal/engine/fields"
	"regia/internal/platform/sqlval"
)

// TransitionView è un passaggio disponibile per l'attore, da mostrare come pulsante.
// Blocked elenca i gate non superati: il pulsante si mostra disabilitato con il motivo.
type TransitionView struct {
	To              string             `json:"to"`
	Label           string             `json:"label"`
	CommentRequired bool               `json:"comment_required"`
	Gates           []facts.GateResult `json:"gates"`
	Blocked         []string           `json:"blocked"`
	// Missing: i nomi dei campi obbligatori che mancano per arrivare alla fase (il portale li elenca sotto il pulsante).
	Missing []string `json:"missing,omitempty"`
	// Forward: il passaggio porta avanti nel percorso (la fase di arrivo viene dopo quella attuale e
	// non è fuori percorso). È quello che l'interfaccia mette in primo piano, non «Rimanda» o «Respingi».
	Forward bool `json:"forward"`
	// Confirm: il passaggio è importante e l'interfaccia chiede conferma (start, close, cancel, reject;
	// vuoto = no). Vedi go_back.go.
	Confirm string `json:"confirm,omitempty"`
	// Back: torna alla fase da cui l'elemento era arrivato (To è già quella fase).
	Back bool `json:"back,omitempty"`
	// Override e Roles: passaggio riservato a un ruolo che l'attore non ha (Reserved, reserved.go).
	// Override: chi amministra lo forza, con motivazione. Roles: a chi spetta, da leggere.
	Override bool   `json:"override,omitempty"`
	Roles    string `json:"roles,omitempty"`
	// CanOverride: il passaggio è bloccato (Blocked) ma chi guarda amministra l'organizzazione e può
	// scavalcare i controlli d'ufficio, con la motivazione (TransitionOpts.Override, ufficio.go).
	CanOverride bool `json:"can_override,omitempty"`
}

// Available elenca i passaggi che l'attore può avviare dallo stato attuale, con l'esito dei gate.
func (s *Service) Available(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) ([]TransitionView, error) {
	out, _, err := s.available(ctx, tx, actor, el, false)
	return out, err
}

// Reserved elenca i passaggi riservati a un ruolo che l'attore non ha sull'elemento (reserved.go):
// quelli che chi amministra può forzare (Override) e quelli che spettano ad altri.
func (s *Service) Reserved(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) ([]TransitionView, error) {
	_, held, err := s.available(ctx, tx, actor, el, true)
	return held, err
}

// available calcola i passaggi disponibili e, se withReserved, quelli riservati a un ruolo che l'attore non ha.
func (s *Service) available(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, withReserved bool) (out, reserved []TransitionView, err error) {
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, nil, err
	}
	out, reserved = []TransitionView{}, []TransitionView{}
	from, ok := core.FindStateByID(fl.States, sqlval.Deref(el.StateID))
	if !ok {
		return out, reserved, nil
	}
	lf := &facts.LazyFacts{S: s.factsService, El: el}
	seen := map[string]bool{}
	list, err := resolveBack(ctx, tx, el, fl, from)
	if err != nil {
		return nil, nil, err
	}
	b := viewBuilder{s: s, ctx: ctx, tx: tx, actor: actor, el: el, fl: fl, from: from, lf: lf}
	var held []heldTransition
	for _, tr := range list {
		if tr.System || !tr.StartsFrom(from) || seen[strings.ToLower(tr.To)] {
			continue
		}
		if tr.When != "" {
			f, err := lf.Get(ctx, tx)
			if err != nil {
				return nil, nil, err
			}
			if !fl.W.Cond(tr.When).Eval(f) {
				continue
			}
		}
		allowed, override, err := s.mayRun(ctx, tx, actor, el, tr)
		if err != nil {
			return nil, nil, err
		}
		if !allowed || override {
			if withReserved && len(tr.Roles) > 0 {
				held = append(held, heldTransition{tr, override})
			}
			continue
		}
		v, err := b.build(tr)
		if err != nil {
			return nil, nil, err
		}
		seen[strings.ToLower(tr.To)] = true
		out = append(out, v)
	}
	// I riservati: solo verso fasi che l'attore non raggiunge già con un passaggio suo.
	for _, h := range held {
		if seen[strings.ToLower(h.tr.To)] {
			continue
		}
		seen[strings.ToLower(h.tr.To)] = true
		v, err := b.reservedView(h)
		if err != nil {
			return nil, nil, err
		}
		reserved = append(reserved, v)
	}
	return out, reserved, nil
}

// heldTransition è un passaggio riservato a un ruolo che l'attore non ha; override dice se chi amministra può forzarlo.
type heldTransition struct {
	tr       core.Transition
	override bool
}

// viewBuilder tiene il contesto con cui si preparano i pulsanti dei passaggi disponibili.
type viewBuilder struct {
	s     *Service
	ctx   context.Context
	tx    pgx.Tx
	actor core.Actor
	el    *core.Element
	fl    *core.Flow
	from  core.State
	lf    *facts.LazyFacts
}

// reservedView prepara la voce di un passaggio riservato: se chi amministra può forzarlo ha anche gate e blocchi, e sempre i ruoli a cui spetta.
func (b viewBuilder) reservedView(h heldTransition) (TransitionView, error) {
	v := TransitionView{To: h.tr.To, Label: h.tr.Label, Gates: []facts.GateResult{}, Blocked: []string{}, Forward: movesForward(b.fl.States, b.from, h.tr.To)}
	var err error
	if h.override {
		if v, err = b.build(h.tr); err != nil {
			return v, err
		}
		v.Override, v.CommentRequired = true, true
	}
	if v.Roles, err = core.ReservedFor(b.ctx, b.tx, b.el.ID, h.tr.Roles); err != nil {
		return v, err
	}
	return v, nil
}

// build prepara il pulsante di un passaggio: gate, avvisi, campi che mancano.
func (b viewBuilder) build(tr core.Transition) (v TransitionView, err error) {
	s, ctx, tx, el, fl := b.s, b.ctx, b.tx, b.el, b.fl
	gates, err := s.CheckGates(ctx, tx, el, fl.W, tr, b.lf)
	if err != nil {
		return v, err
	}
	v = TransitionView{To: tr.To, Label: tr.Label, CommentRequired: tr.CommentRequired, Gates: gates, Blocked: []string{},
		Forward: movesForward(fl.States, b.from, tr.To), Confirm: confirmOf(fl.W, fl.States, tr), Back: tr.Back}
	if target, ok := core.FindState(fl.States, tr.To); ok {
		ws, err := s.transitionWarnings(ctx, tx, el, core.TransitionStep{From: b.from, To: target, Label: tr.Label, Confirm: v.Confirm})
		if err != nil {
			return v, err
		}
		v.Gates = append(v.Gates, warningGates(ws)...)
		warns, blocks := splitBlocks(ws)
		for _, bl := range blocks {
			v.Blocked = append(v.Blocked, bl.Message)
		}
		v.CommentRequired = v.CommentRequired || warningsNeedReason(warns)
	}
	for _, g := range gates {
		if !g.Passed {
			v.Blocked = append(v.Blocked, g.Message)
		}
	}
	if target, ok := core.FindState(fl.States, tr.To); ok {
		if err := b.phaseGates(&v, tr, target); err != nil {
			return v, err
		}
	}
	v.CanOverride = len(v.Blocked) > 0 && config.ActsAsAdmin(b.actor)
	return v, nil
}

// phaseGates aggiunge al pulsante i campi obbligatori della fase di arrivo e quelli dell'esito dell'approvazione.
func (b viewBuilder) phaseGates(v *TransitionView, tr core.Transition, target core.State) error {
	missing, err := b.s.MissingForPhase(b.ctx, b.tx, b.el, b.fl.States, target, b.lf)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		msg := fields.RequiredMessage(target.Name, missing)
		v.Gates = append(v.Gates, facts.GateResult{Key: "required_fields", Name: "Campi obbligatori", Message: msg})
		v.Blocked = append(v.Blocked, msg)
		v.Missing = missing
	}
	msg, err := b.s.approvalExitMissing(b.ctx, b.tx, b.el, b.fl, tr, target, b.lf)
	if err != nil {
		return err
	}
	if msg != "" {
		v.Gates = append(v.Gates, facts.GateResult{Key: "outcome_fields", Name: "Campi della fase dopo l'approvazione", Message: msg})
		v.Blocked = append(v.Blocked, msg)
	}
	return nil
}
