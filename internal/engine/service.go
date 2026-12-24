package engine

import (
	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/facts"
	"regia/internal/engine/fields"
	"regia/internal/engine/lifecycle"
	"regia/internal/engine/process"
	"regia/internal/engine/search"
	"regia/internal/engine/visibility"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService       = core.Service
	visibilityService = visibility.Service
	fieldsService     = fields.Service
	factsService      = facts.Service
	elementService    = element.Service
	automationService = automation.Service
	processService    = process.Service
	lifecycleService  = lifecycle.Service
	searchService     = search.Service
)

// Service è il motore degli elementi: riunisce i servizi dei sottopacchetti, così chi lo usa da
// fuori trova ogni metodo qui. Lavora dentro la transazione che passa il chiamante e ospita ciò
// che i moduli vi registrano (guardie, fatti, azioni, campi di ricerca).
type Service struct {
	*coreService
	*visibilityService
	*fieldsService
	*factsService
	*elementService
	*automationService
	*processService
	*lifecycleService
	*searchService
}

// New crea il motore senza moduli registrati: guardie, fatti e azioni li aggiungono i moduli
// all'avvio.
func New() *Service {
	s := newService()
	*s.coreService = core.Service{Hooks: core.Hooks{
		Guards:      map[string]core.GuardFunc{},
		Facts:       map[string][]core.FactsSource{},
		ModuleFacts: map[string][]core.FactsSource{},
		Actions:     map[string]core.ActionDef{},
		Linked:      map[string][]core.LinkedFunc{},
	}}
	// La variante di processo si sceglie anche dopo la creazione, quando cambia un campo.
	s.OnFieldsChanged(s.VariantOnChange)
	return s
}

// newService crea i servizi dei sottopacchetti dal basso verso l'alto e li riunisce.
func newService() *Service {
	s := &Service{}
	s.coreService = &core.Service{}
	s.visibilityService = visibility.New(s.coreService)
	s.fieldsService = fields.New(s.coreService)
	s.factsService = facts.New(s.coreService, s.visibilityService, s.fieldsService)
	s.elementService = element.New(s.coreService, s.visibilityService)
	s.automationService = automation.New(s.coreService, s.visibilityService, s.factsService)
	s.processService = process.New(s.coreService, s.visibilityService, s.factsService, s.automationService)
	s.lifecycleService = lifecycle.New(s.coreService, s.visibilityService, s.fieldsService, s.factsService, s.elementService, s.automationService, s.processService)
	s.searchService = search.New(s.coreService, s.visibilityService)
	s.automationService.Upstream = s
	return s
}
