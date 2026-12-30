package notify

import (
	"slices"

	"regia/internal/platform/i18n"
)

func init() { i18n.Register(textsPush()) }

// outcomes sono gli eventi che raccontano com'è finita: negli altri dello stesso tipo c'è qualcosa da fare.
var outcomes = map[string][]string{
	KindApproval:        {"by_admin_approved", "by_admin_deferred", "by_admin_rejected", "not_ratified", "ratified", "withdrawn"},
	KindReview:          {"decided", "submitted", "dispute_changed", "dispute_confirmed"},
	KindReferent:        {"clarify_answered", "close_closed", "close_declined", "question_answered", "request_corrected", "return_answered"},
	KindRequirement:     {"exception_approved", "exception_rejected", "exception_revoked", "verified"},
	KindDocument:        {"approved"},
	KindReport:          {"submitted"},
	KindTimesheet:       {"approved", "correction_declined"},
	KindRisk:            {"risk_accepted", "incident_classified"},
	KindExternalService: {"settled"},
	KindConfigChange:    {"approved", "rejected", "superseded", "withdrawn"},
}

// PushText è la frase che si legge sul dispositivo, anche a schermo bloccato: dice che cosa è successo, mai su quale
// elemento né per mano di chi.
func PushText(lang string, it Item) string {
	key := "push." + it.Kind
	if slices.Contains(outcomes[it.Kind], payloadStr(it, "event")) {
		key += ".news"
	}
	if !i18n.Has(key) {
		key = "push.other"
	}
	return i18n.T(lang, key)
}

func textsPush() map[string]i18n.Msg {
	return map[string]i18n.Msg{
		"push.approval":              {It: "Una firma aspetta la tua decisione.", En: "An approval is waiting for your decision."},
		"push.approval.news":         {It: "Ci sono novità su un'approvazione che ti riguarda.", En: "There is news on an approval that concerns you."},
		"push.mention":               {It: "Qualcuno ti ha citato.", En: "Someone mentioned you."},
		"push.review":                {It: "Una valutazione ti aspetta.", En: "An assessment is waiting for you."},
		"push.review.news":           {It: "Una valutazione che ti riguarda è andata avanti.", En: "An assessment that concerns you has moved on."},
		"push.sla":                   {It: "Una valutazione sta per scadere o è in ritardo.", En: "An assessment is due soon or late."},
		"push.referent":              {It: "Qualcuno aspetta una tua risposta.", En: "Someone is waiting for your answer."},
		"push.referent.news":         {It: "È arrivata una risposta che aspettavi.", En: "An answer you were waiting for has arrived."},
		"push.requirement":           {It: "Un requisito o una deroga ti aspetta.", En: "A requirement or a waiver is waiting for you."},
		"push.requirement.news":      {It: "Ci sono novità su un requisito o una deroga.", En: "There is news on a requirement or a waiver."},
		"push.document":              {It: "Un documento ti aspetta.", En: "A document is waiting for you."},
		"push.document.news":         {It: "Un documento è stato approvato.", En: "A document has been approved."},
		"push.report":                {It: "C'è un avanzamento da scrivere.", En: "There is a status report to write."},
		"push.report.news":           {It: "È uscito un nuovo avanzamento.", En: "A new status report is out."},
		"push.project":               {It: "Un progetto ti aspetta.", En: "A project is waiting for you."},
		"push.timesheet":             {It: "Ci sono ore da guardare.", En: "There are hours to look at."},
		"push.timesheet.news":        {It: "Hai una risposta sulle tue ore.", En: "You have an answer on your hours."},
		"push.risk":                  {It: "Un rischio o un incidente ti aspetta.", En: "A risk or an incident is waiting for you."},
		"push.risk.news":             {It: "Ci sono novità su un rischio o un incidente.", En: "There is news on a risk or an incident."},
		"push.vulnerability":         {It: "La sicurezza di un'applicazione chiede attenzione.", En: "The security of an application needs attention."},
		"push.external_service":      {It: "Un servizio esterno ti aspetta.", En: "An external service is waiting for you."},
		"push.external_service.news": {It: "Hai una risposta su un servizio esterno.", En: "You have an answer on an external service."},
		"push.access":                {It: "Ci sono accessi da controllare.", En: "There are accesses to check."},
		"push.config_change":         {It: "Una modifica alla configurazione aspetta la tua decisione.", En: "A configuration change is waiting for your decision."},
		"push.config_change.news":    {It: "Hai una risposta su una modifica alla configurazione.", En: "You have an answer on a configuration change."},
		"push.audit":                 {It: "Un audit ti aspetta.", En: "An audit is waiting for you."},
		"push.role":                  {It: "Hai un nuovo ruolo.", En: "You have a new role."},
		"push.program":               {It: "Ci sono novità su un programma.", En: "There is news on a program."},
		"push.meeting":               {It: "Una seduta è cambiata.", En: "A meeting has changed."},
		"push.budget":                {It: "Ci sono novità sul budget.", En: "There is news on the budget."},
		"push.delegation":            {It: "È cambiata una sostituzione che ti riguarda.", En: "A substitution that concerns you has changed."},
		"push.correction":            {It: "È stato corretto un dato di cui ti occupi.", En: "A value you look after has been corrected."},
		"push.by_admin":              {It: "Chi amministra ha deciso al posto tuo.", En: "An administrator decided on your behalf."},
		"push.comment":               {It: "C'è un nuovo commento.", En: "There is a new comment."},
		"push.phase":                 {It: "Qualcosa che segui è andato avanti.", En: "Something you follow has moved on."},
		"push.org":                   {It: "Hai un avviso dalla tua organizzazione.", En: "You have a notice from your organization."},
		"push.automation":            {It: "Una regola automatica ti avvisa.", En: "An automatic rule is notifying you."},
		"push.ai":                    {It: "C'è un avviso sull'uso dell'AI.", En: "There is a notice about AI usage."},
		"push.other":                 {It: "Hai un nuovo avviso.", En: "You have a new notice."},
		"push.many":                  {It: "Hai {count} nuovi avvisi.", En: "You have {count} new notices."},
		"push.test":                  {It: "Funziona: gli avvisi di Regia arrivano su questo dispositivo.", En: "It works: Regia notices reach this device."},
	}
}
