package configuration

import (
	"regia/internal/engine"
)

// PublishBody è il corpo della pubblicazione e della sua anteprima.
type PublishBody struct {
	Notes         string                 `json:"notes"`
	EffectiveFrom string                 `json:"effective_from"`
	EffectiveTo   string                 `json:"effective_to"`
	Transition    *engine.TransitionRule `json:"transition"`
}

// Input prepara la pubblicazione del processo verificando il formato delle date di inizio e fine validità.
func (b PublishBody) Input() (engine.PublishInput, error) {
	in := engine.PublishInput{Notes: b.Notes, Transition: b.Transition}
	var err error
	if in.EffectiveFrom, err = engine.ParseVigoreDate(b.EffectiveFrom); err != nil {
		return in, err
	}
	if in.EffectiveTo, err = engine.ParseVigoreDate(b.EffectiveTo); err != nil {
		return in, engine.InvalidValue("effective_to", "data non valida: usa AAAA-MM-GG")
	}
	return in, nil
}
