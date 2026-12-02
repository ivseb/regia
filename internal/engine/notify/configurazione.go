package notify

import "regia/internal/platform/i18n"

// KindConfigChange: modifiche sensibili alla configurazione che aspettano una seconda firma
// («quattro occhi», docs/sviluppo/quattro-occhi.md). Eventi nel payload:
//   - proposed: {by} ha preparato la modifica «{title}» e aspetta la tua approvazione;
//   - approved: la tua modifica «{title}» è stata approvata ed è in vigore;
//   - rejected: la tua modifica «{title}» è stata rifiutata ({note});
//   - superseded: la tua modifica «{title}» non vale più perché l'oggetto è cambiato;
//   - withdrawn: chi l'aveva preparata l'ha ritirata.
//
// Non è legata a un elemento: apre la pagina della proposta (payload proposal_id).
const KindConfigChange = "config_change"

func init() {
	Kinds = append(Kinds, KindConfigChange)
	i18n.Register(map[string]i18n.Msg{
		"notify.config_change":            {It: "Modifica alla configurazione: {title}", En: "Configuration change: {title}"},
		"notify.config_change.proposed":   {It: "{by} ha preparato una modifica a «{title}» e aspetta la tua approvazione", En: "{by} prepared a change to “{title}” and is waiting for your approval"},
		"notify.config_change.approved":   {It: "{by} ha approvato la tua modifica a «{title}»: ora è in vigore", En: "{by} approved your change to “{title}”: it is now in force"},
		"notify.config_change.rejected":   {It: "{by} ha rifiutato la tua modifica a «{title}»: {note}", En: "{by} rejected your change to “{title}”: {note}"},
		"notify.config_change.superseded": {It: "La tua modifica a «{title}» non vale più: l'oggetto è cambiato. Va rifatta", En: "Your change to “{title}” is no longer valid: the object has changed. Please redo it"},
		"notify.config_change.withdrawn":  {It: "{by} ha ritirato la modifica a «{title}»", En: "{by} withdrew the change to “{title}”"},
	})
}

// ConfigChangeLink è il percorso dell'interfaccia che apre la notifica (per le email).
func ConfigChangeLink(payload map[string]any) string {
	if id, _ := payload["proposal_id"].(string); id != "" {
		return "/configurazione/modifiche/" + id
	}
	return "/configurazione/modifiche"
}
