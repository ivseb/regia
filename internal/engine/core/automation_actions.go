package core

// Azioni delle automazioni (docs/development/automations.md). Sono del motore, come assign_role:
// non dipendono da un modulo. Agiscono con l'autorità della versione pubblicata del processo
// (chi pubblica ha process.admin), non con i permessi di chi causa l'evento; nelle esecuzioni
// a tempo l'attore è «Automazione» (nessun membro).
const (
	ActionSetField     = "set_field"
	ActionNotify       = "notify"
	ActionComment      = "add_comment"
	ActionCreateLinked = "create_linked"
	ActionWebhook      = "webhook"
	ActionSetPhase     = "set_phase"
)

// AutomationKinds sono le azioni che il nucleo esegue da sé, senza un modulo che le registri.
var AutomationKinds = map[string]bool{ActionSetField: true, ActionNotify: true, ActionComment: true, ActionCreateLinked: true, ActionWebhook: true, ActionSetPhase: true, ActionSetLinkedPhase: true}

// --- Webhook ---

// WebhookEvent è l'evento che un'azione di regola invia al webhook scelto (fuori dal catalogo
// degli eventi a cui ci si iscrive: lo riceve solo il webhook indicato nella regola).
const WebhookEvent = "automation.rule"
