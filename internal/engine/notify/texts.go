package notify

import "regia/internal/platform/i18n"

// Testi delle notifiche e delle email, nelle due lingue. Si scrivono
// nella lingua di chi le riceve. Stile inglese: GLOSSARIO.md (item, request, review team…).
// Segnaposto {nome}: actor, key, e i campi del payload con lo stesso nome.
func init() {
	i18n.Register(textsMail())
	i18n.Register(textsWords())
	i18n.Register(textsMentions())
	i18n.Register(textsReviews())
	i18n.Register(textsRequirements())
	i18n.Register(textsRisks())
}

// textsMail raccoglie i testi per email.
func textsMail() map[string]i18n.Msg {
	return map[string]i18n.Msg{
		// Email
		"mail.subject.one":    {It: "[Regia] {text}", En: "[Regia] {text}"},
		"mail.subject.many":   {It: "[Regia] {count} nuove notifiche", En: "[Regia] {count} new notifications", OneIt: "[Regia] 1 nuova notifica", OneEn: "[Regia] 1 new notification"},
		"mail.intro":          {It: "Novità su Regia:", En: "What's new in Regia:"},
		"mail.all":            {It: "Tutte le notifiche: {url}", En: "All notifications: {url}"},
		"mail.prefs":          {It: "Puoi scegliere quali email ricevere nelle preferenze delle notifiche.", En: "You can choose which emails you get in your notification preferences."},
		"mail.invite.subject": {It: "[Regia] Invito in {tenant}", En: "[Regia] Invitation to {tenant}"},
		"mail.invite.body": {
			It: "Sei stato invitato a usare Regia in {tenant}.\n\nPer accettare apri questo link entro il {expires}:\n{url}\n\nSe non ti aspettavi questo invito, ignora il messaggio.\n",
			En: "You have been invited to use Regia in {tenant}.\n\nTo accept, open this link by {expires}:\n{url}\n\nIf you weren't expecting this invitation, ignore this message.\n"},
		"mail.password.subject": {It: "[Regia] Scegli la tua password", En: "[Regia] Choose your password"},
		"mail.password.body": {
			It: "Per scegliere la password di Regia ({tenant}) apri questo link entro il {expires}:\n{url}\n\nSe non hai chiesto nulla, ignora il messaggio.\n",
			En: "To choose your Regia password ({tenant}), open this link by {expires}:\n{url}\n\nIf you didn't ask for this, ignore this message.\n"},
	}
}

// textsWords raccoglie i testi per parole di servizio.
func textsWords() map[string]i18n.Msg {
	return map[string]i18n.Msg{
		// Parole di servizio
		"notify.system":       {It: "Sistema", En: "System"},
		"notify.an_item":      {It: "un elemento", En: "an item"},
		"notify.an_app":       {It: "un'applicazione", En: "an application"},
		"notify.due_suffix":   {It: " entro il {due}", En: " by {due}"},
		"notify.status.green": {It: "verde", En: "green"},
		"notify.status.amber": {It: "giallo", En: "amber"},
		"notify.status.red":   {It: "rosso", En: "red"},
	}
}

// textsMentions raccoglie i testi per menzioni, commenti, ruoli, fasi e chiarimenti.
func textsMentions() map[string]i18n.Msg {
	return map[string]i18n.Msg{
		// Menzioni, commenti, ruoli, fasi
		"notify.mention.inline":          {It: "{actor} ti ha menzionato in una discussione su una frase di {key}", En: "{actor} mentioned you in a discussion on a sentence of {key}"},
		"notify.mention":                 {It: "{actor} ti ha menzionato in {key}", En: "{actor} mentioned you in {key}"},
		"notify.comment.inline_comment":  {It: "{actor} ha commentato una frase di {key}", En: "{actor} commented on a sentence of {key}"},
		"notify.comment.inline_reply":    {It: "{actor} ha risposto in una discussione su {key}", En: "{actor} replied in a discussion on {key}"},
		"notify.comment.inline_resolved": {It: "{actor} ha risolto la tua discussione su {key}", En: "{actor} resolved your discussion on {key}"},
		"notify.comment.inline_reopened": {It: "{actor} ha riaperto la tua discussione su {key}", En: "{actor} reopened your discussion on {key}"},
		"notify.comment":                 {It: "{actor} ha commentato {key}", En: "{actor} commented on {key}"},
		"notify.role.group":              {It: "{actor} ha assegnato al tuo gruppo il ruolo {role} su {key}", En: "{actor} assigned the {role} role on {key} to your group"},
		"notify.role":                    {It: "{actor} ti ha assegnato il ruolo {role} su {key}", En: "{actor} assigned you the {role} role on {key}"},
		"notify.phase":                   {It: "{key} è passata da {from} a {to}", En: "{key} moved from {from} to {to}"},
		"notify.approval.nobody":         {It: "Nessuno può decidere l'approvazione di {key} (fase {stage}): indica chi decide, o decidi d'ufficio", En: "No one can decide the approval of {key} (phase {stage}): say who decides, or decide as administrator"},
		"notify.approval":                {It: "Approvazione in attesa della tua decisione: {key} (fase {stage})", En: "Approval waiting for your decision: {key} (phase {stage})"},
		"notify.referent":                {It: "Sei referente del team sull'impatto {key}", En: "You are the team lead on impact {key}"},
		// «Non mi serve più»: il richiedente chiede di chiudere la richiesta; chi la segue risponde.
		"notify.referent.close_requested": {It: "{actor} chiede di chiudere {key}: non gli serve più. La decidi tu: «{quote}»", En: "{actor} asks to close {key}: it is no longer needed. It is yours to decide: “{quote}”"},
		"notify.referent.close_closed":    {It: "{actor} ha chiuso {key}, come avevi chiesto", En: "{actor} closed {key}, as you asked"},
		"notify.referent.close_declined":  {It: "{actor} non chiude {key}: «{quote}»", En: "{actor} is not closing {key}: “{quote}”"},
		// «Sollecita»: il richiedente ricorda a chi segue la richiesta che aspetta.
		"notify.referent.follow_nudge": {It: "{actor} aspetta una risposta su {key}: «{quote}»", En: "{actor} is waiting for an answer on {key}: “{quote}”"},
		"notify.referent.doc_nudge":    {It: "{actor} aspetta il documento «{document}» del progetto {project}", En: "{actor} is waiting for the document “{document}” of project {project}"},
		// Chiarimenti: domande e risposte tra chi segue la richiesta e il richiedente.
		"notify.referent.clarify_asked":     {It: "{actor} ti chiede un chiarimento su {key}: «{quote}»", En: "{actor} asks you for a clarification on {key}: “{quote}”"},
		"notify.referent.clarify_answered":  {It: "{actor} ha risposto alla tua domanda su {key}: «{quote}»", En: "{actor} answered your question on {key}: “{quote}”"},
		"notify.referent.return_answered":   {It: "{actor} ha risposto a quello che avevi chiesto su {key}: «{quote}»", En: "{actor} replied to what you asked on {key}: “{quote}”"},
		"notify.referent.request_corrected": {It: "{actor} ha corretto {key} dopo averla inviata", En: "{actor} corrected {key} after sending it"},
		"notify.referent.question_asked":    {It: "{actor} ti chiede di rispondere su {key}: «{quote}»", En: "{actor} asks you to answer on {key}: “{quote}”"},
		"notify.referent.question_answered": {It: "{actor} ha risposto alla domanda aperta su {key}: «{quote}»", En: "{actor} answered the open question on {key}: “{quote}”"},
		"notify.referent.estimate_nudge":    {It: "{actor} aspetta la stima dell'impatto {key} (richiesta {request})", En: "{actor} is waiting for the estimate of impact {key} (request {request})"},
	}
}

// textsReviews raccoglie i testi per valutazioni e status report.
func textsReviews() map[string]i18n.Msg {
	return map[string]i18n.Msg{
		// Valutazioni
		"notify.review.opened":            {It: "Nuova valutazione per il team {team}: {key}", En: "New review for the {team} team: {key}"},
		"notify.review.unassigned":        {It: "Nessuno dà ancora il parere «{team}»: {key} aspetta che tu indichi chi", En: "No one gives the “{team}” opinion yet: {key} is waiting for you to say who"},
		"notify.review.section":           {It: "{actor} ti ha assegnato la sezione «{section}» di {key}", En: "{actor} assigned you the “{section}” section of {key}"},
		"notify.review.submitted":         {It: "{key} è stata inviata al team {team}", En: "{key} was sent to the {team} team"},
		"notify.review.clarification":     {It: "Il team {team} chiede chiarimenti su {key}", En: "The {team} team asks for clarification on {key}"},
		"notify.review.decided":           {It: "Esito di {key}: {outcome}", En: "Outcome of {key}: {outcome}"},
		"notify.review.dispute":           {It: "{actor} non è d'accordo con l'esito di {key} ({outcome}): decidi tu", En: "{actor} disagrees with the outcome of {key} ({outcome}): the decision is yours"},
		"notify.review.dispute_confirmed": {It: "Disaccordo su {key}: l'esito resta {outcome}", En: "Disagreement on {key}: the outcome stays {outcome}"},
		"notify.review.dispute_changed":   {It: "Disaccordo su {key}: l'esito cambia in {outcome}", En: "Disagreement on {key}: the outcome changes to {outcome}"},
		"notify.review":                   {It: "Valutazione {key}", En: "Review {key}"},
		"notify.sla.reminder":             {It: "{key} scade il {due} (team {team})", En: "{key} is due on {due} ({team} team)"},
		"notify.sla.overdue":              {It: "{key} è in ritardo: scadeva il {due}", En: "{key} is overdue: it was due on {due}"},
		"notify.sla.escalation":           {It: "Escalation: {key} è in ritardo di {late_days} giorni lavorativi (team {team})", En: "Escalation: {key} is {late_days} business days late ({team} team)"},
		"notify.sla.compile_reminder":     {It: "{key} va compilata entro il {due}: il team {team} la aspetta", En: "{key} must be filled in by {due}: the {team} team is waiting for it"},
		"notify.sla.compile_overdue":      {It: "{key} andava compilata entro il {due}: il team {team} la aspetta ancora", En: "{key} had to be filled in by {due}: the {team} team is still waiting for it"},
		"notify.sla.phase_limit":          {It: "{key} è in «{phase}» da {days} giorni lavorativi: il limite è {limit}", En: "{key} has been in “{phase}” for {days} business days: the limit is {limit}"},
		"notify.sla.watch":                {It: "{key} è in ritardo di {late_days} giorni lavorativi (team {team})", En: "{key} is {late_days} business days late ({team} team)"},
		"notify.sla.chased":               {It: "Sollecito: «{what}» aspetta da {days} giorni lavorativi (progetto «{project}»)", En: "Reminder: “{what}” has been waiting for {days} business days (project “{project}”)"},
		"notify.sla":                      {It: "Scadenza di {key}", En: "Deadline of {key}"},

		// Status report
		"notify.report.due":              {It: "Status report di {key} da scrivere entro il {due}", En: "Status report of {key} to write by {due}"},
		"notify.report.overdue":          {It: "Status report di {key} in ritardo: era atteso il {due}", En: "Status report of {key} is overdue: it was expected on {due}"},
		"notify.report.submitted":        {It: "Nuovo status report di {key} (stato {status})", En: "New status report of {key} (status {status})"},
		"notify.report.update_requested": {It: "{actor} chiede un aggiornamento dello status report di {key}", En: "{actor} asks for an updated status report of {key}"},
		"notify.report":                  {It: "Status report di {key}", En: "Status report of {key}"},
	}
}

// textsRequirements raccoglie i testi per requisiti, deroghe e documenti.
func textsRequirements() map[string]i18n.Msg {
	return map[string]i18n.Msg{
		// Requisiti e deroghe
		"notify.requirement.assigned":           {It: "Nuovo requisito da realizzare: {key}", En: "New requirement to implement: {key}"},
		"notify.requirement.to_verify":          {It: "{key} è pronto per la verifica ({application})", En: "{key} is ready for verification ({application})"},
		"notify.requirement.verified":           {It: "{key} è stato verificato ({impact})", En: "{key} was verified ({impact})"},
		"notify.requirement.bulk_ready":         {It: "Requisiti realizzati su {key}: {count}. Verifica quelli che spettano a te", En: "Requirements implemented on {key}: {count}. Verify the ones that are up to you"},
		"notify.requirement.bulk_verified":      {It: "Requisiti verificati su {key}: {count}", En: "Requirements verified on {key}: {count}"},
		"notify.requirement.rejected":           {It: "Verifica non superata: {key} ({impact})", En: "Verification failed: {key} ({impact})"},
		"notify.requirement.exception_approved": {It: "Deroga {exception} approvata per {requirement}", En: "Waiver {exception} approved for {requirement}"},
		"notify.requirement.exception_rejected": {It: "Deroga {exception} respinta per {requirement}", En: "Waiver {exception} rejected for {requirement}"},
		"notify.requirement.exception_expiring": {It: "La deroga {exception} su {requirement} scade il {expires_on}", En: "Waiver {exception} on {requirement} expires on {expires_on}"},
		"notify.requirement.exception_expired":  {It: "Deroga scaduta: {requirement} è di nuovo da realizzare", En: "Waiver expired: {requirement} is to be implemented again"},
		"notify.requirement.exception_revoked":  {It: "Deroga revocata: {requirement} è di nuovo da realizzare", En: "Waiver revoked: {requirement} is to be implemented again"},
		"notify.requirement":                    {It: "Requisito {key}", En: "Requirement {key}"},

		// Knowledge
		"notify.document.review_due":              {It: "Revisione periodica di {key} entro il {due}", En: "Periodic review of {key} by {due}"},
		"notify.document.review_overdue":          {It: "Revisione periodica di {key} in ritardo: era prevista il {due}", En: "Periodic review of {key} is overdue: it was scheduled for {due}"},
		"notify.document.approved":                {It: "{key} è stato approvato (versione {version})", En: "{key} was approved (version {version})"},
		"notify.document.rejected":                {It: "{key} è tornato in bozza dopo la revisione", En: "{key} went back to draft after the review"},
		"notify.document.reading_requested":       {It: "Devi leggere e confermare {key} (versione {version}){due}", En: "You need to read and confirm {key} (version {version}){due}"},
		"notify.document.reading_reminder":        {It: "Promemoria: conferma di aver letto {key} (versione {version}){due}", En: "Reminder: confirm you have read {key} (version {version}){due}"},
		"notify.document.reading_overdue":         {It: "Lettura in ritardo: conferma {key} (versione {version}), era prevista il {due}", En: "Reading overdue: confirm {key} (version {version}), it was due on {due}"},
		"notify.document.reading_reopened":        {It: "Nuova versione di {key}: conferma di averla letta (versione {version}){due}", En: "New version of {key}: confirm you have read it (version {version}){due}"},
		"notify.document.reading_overdue_summary": {It: "Campagna di lettura in ritardo su {key}: mancano {missing} conferme", En: "Reading campaign overdue on {key}: {missing} confirmations missing", OneIt: "Campagna di lettura in ritardo su {key}: manca 1 conferma", OneEn: "Reading campaign overdue on {key}: 1 confirmation missing"},
		"notify.document":                         {It: "Documento {key}", En: "Document {key}"},
	}
}

// textsRisks raccoglie i testi per rischi, fornitori, incidenti e vulnerabilità.
func textsRisks() map[string]i18n.Msg {
	return map[string]i18n.Msg{
		// Rischi, fornitori, incidenti
		"notify.risk.risk_accepted":           {It: "Accettazione del rischio {key} approvata fino al {until}", En: "Acceptance of risk {key} approved until {until}"},
		"notify.risk.risk_rejected":           {It: "Accettazione del rischio {key} non approvata", En: "Acceptance of risk {key} not approved"},
		"notify.risk.risk_acceptance_expired": {It: "Accettazione del rischio {key} scaduta: va rivalutato", En: "Acceptance of risk {key} expired: it needs reassessing"},
		"notify.risk.risk_review_due":         {It: "Revisione del rischio {key} entro il {due}", En: "Review of risk {key} by {due}"},
		"notify.risk.risk_treatment_due":      {It: "Trattamento del rischio {key} in scadenza il {due}", En: "Treatment of risk {key} due on {due}"},
		"notify.risk.contract_expiring":       {It: "Il contratto {contract} con {provider} scade il {end_date}", En: "The {contract} contract with {provider} expires on {end_date}"},
		"notify.risk.incident_classified":     {It: "Incidente {key} {outcome} secondo {scheme}: notifiche da preparare", En: "Incident {key} {outcome} under {scheme}: notifications to prepare"},
		"notify.risk.notification_due":        {It: "Notifica {stage} ({scheme}) di {key} da inviare entro {due}", En: "{stage} notification ({scheme}) of {key} to send by {due}"},
		"notify.risk.notification_overdue":    {It: "Notifica {stage} ({scheme}) di {key} scaduta: era attesa entro {due}", En: "{stage} notification ({scheme}) of {key} is overdue: it was expected by {due}"},
		"notify.risk":                         {It: "Rischi e incidenti: {key}", En: "Risks and incidents: {key}"},

		// Vulnerabilità
		"notify.vuln.count":                   {It: "{count} vulnerabilità", En: "{count} vulnerabilities", OneIt: "1 vulnerabilità", OneEn: "1 vulnerability"},
		"notify.vuln.vuln_due_soon":           {It: "{n} su {key} scadono entro il {due}", En: "{n} on {key} are due by {due}"},
		"notify.vuln.vuln_overdue":            {It: "{n} su {key} scadute ({step}), la più vecchia da {days} giorni", En: "{n} on {key} overdue ({step}), the oldest for {days} days"},
		"notify.vuln.vuln_exception_approved": {It: "Eccezione {exception} su {key} approvata fino al {until}", En: "Exception {exception} on {key} approved until {until}"},
		"notify.vuln.vuln_exception_rejected": {It: "Eccezione {exception} su {key} non approvata", En: "Exception {exception} on {key} not approved"},
		"notify.vuln.vuln_exception_expiring": {It: "L'eccezione {exception} su {key} scade il {until}", En: "Exception {exception} on {key} expires on {until}"},
		"notify.vuln.vuln_exception_expired":  {It: "Eccezione {exception} su {key} scaduta: le vulnerabilità tornano da correggere", En: "Exception {exception} on {key} expired: the vulnerabilities are to be fixed again"},
		"notify.vuln.vuln_exception_revoked":  {It: "Eccezione {exception} su {key} chiusa in anticipo: le vulnerabilità tornano da correggere", En: "Exception {exception} on {key} closed early: the vulnerabilities are to be fixed again"},
		"notify.vuln.security_ask":            {It: "La sicurezza ti ha chiesto qualcosa su {key}: rispondi da «Le mie applicazioni»", En: "Security has asked you something about {key}: answer from “My applications”"},
		"notify.vuln.closure_waiting":         {It: "{actor} dice che un problema di {key} non conta: serve la tua conferma", En: "{actor} says a problem in {key} does not count: your confirmation is needed"},
		"notify.vuln.closure_decided":         {It: "{actor} ha risposto sul problema di {key} che avevi dichiarato non contare", En: "{actor} answered about the problem in {key} you had said does not count"},
		"notify.vuln.security_report":         {It: "Il report «Sicurezza in sintesi» di questo mese è pronto", En: "This month's “Security at a glance” report is ready"},
		"notify.vuln.protection_soon":         {It: "La prova della protezione «{protection}» scade il {until}: riprovala, o smette di contare", En: "The test of protection “{protection}” expires on {until}: test it again, or it stops counting"},
		"notify.vuln.protection_ended":        {It: "La prova della protezione «{protection}» è scaduta il {until}: i problemi che fermava sono tornati urgenti", En: "The test of protection “{protection}” expired on {until}: the problems it stopped are urgent again"},
		"notify.vuln.connection_stopped":      {It: "{key} non manda più dati a Regia dal {since}: controlla la sua pipeline", En: "{key} has sent no data to Regia since {since}: check its pipeline"},
		"notify.vuln.connections_stopped":     {It: "{count} applicazioni hanno appena smesso di mandare dati a Regia", En: "{count} applications have just stopped sending data to Regia", OneIt: "Un'applicazione ha appena smesso di mandare dati a Regia", OneEn: "One application has just stopped sending data to Regia"},
		"notify.vuln.app_opened":              {It: "Con l'ultimo rilascio {key} si raggiunge da Internet ({environment})", En: "Since its latest release {key} can be reached from the Internet ({environment})"},
		"notify.vuln.app_opened_confirm":      {It: "L'ultimo rilascio dice che {key} si raggiunge da Internet ({environment}), a Regia risulta di no: va confermato", En: "The latest release says {key} can be reached from the Internet ({environment}), Regia says otherwise: it needs confirming"},
		"notify.vuln.app_opened_waiting":      {It: "L'ultimo rilascio dice che {key} si raggiunge da Internet ({environment}), a Regia risulta di no: la sicurezza deve confermarlo", En: "The latest release says {key} can be reached from the Internet ({environment}), Regia says otherwise: security has to confirm it"},
		"notify.vuln.apps_opened":             {It: "Gli ultimi rilasci hanno aperto a Internet {count} applicazioni", En: "The latest releases have opened {count} applications to the Internet"},
		"notify.vuln.app_exploited":           {It: "{key} ha {count} problemi già usati in attacchi reali, il primo da correggere entro il {due}", En: "{key} has {count} problems already used in real attacks, the first to be fixed by {due}", OneIt: "{key} ha un problema già usato in attacchi reali, da correggere entro il {due}", OneEn: "{key} has a problem already used in real attacks, to be fixed by {due}"},
		"notify.vuln.app_exploited_undated":   {It: "{key} ha {count} problemi già usati in attacchi reali", En: "{key} has {count} problems already used in real attacks", OneIt: "{key} ha un problema già usato in attacchi reali", OneEn: "{key} has a problem already used in real attacks"},
		"notify.vuln.app_exploited_accepted":  {It: "{count} rischi accettati su {key} sono ora usati in attacchi reali: la decisione va rivista", En: "{count} accepted risks on {key} are now used in real attacks: the decision needs another look", OneIt: "Un rischio accettato su {key} è ora usato in attacchi reali: la decisione va rivista", OneEn: "An accepted risk on {key} is now used in real attacks: the decision needs another look"},
		"notify.vuln.apps_exploited":          {It: "{count} applicazioni hanno problemi appena risultati usati in attacchi reali", En: "{count} applications have problems just found to be used in real attacks"},
		"notify.vuln.app_secrets":             {It: "Nel codice di {key} ci sono {count} segreti ancora validi: vanno revocati, il primo entro il {due}", En: "The code of {key} contains {count} secrets that still work: revoke them, the first by {due}", OneIt: "Nel codice di {key} c'è un segreto ancora valido: va revocato entro il {due}", OneEn: "The code of {key} contains a secret that still works: revoke it by {due}"},
		"notify.vuln.app_secrets_undated":     {It: "Nel codice di {key} ci sono {count} segreti ancora validi: vanno revocati", En: "The code of {key} contains {count} secrets that still work: revoke them", OneIt: "Nel codice di {key} c'è un segreto ancora valido: va revocato", OneEn: "The code of {key} contains a secret that still works: revoke it"},
		"notify.vuln.apps_secrets":            {It: "Nel codice di {count} applicazioni ci sono segreti ancora validi", En: "The code of {count} applications contains secrets that still work"},
		"notify.vuln.release_unapproved":      {It: "{key} {version} è in uso ({environment}) senza aver chiesto il via libera", En: "{key} {version} is in use ({environment}) and nobody asked for the go-ahead"},
		"notify.vuln.release_refused":         {It: "{key} {version} è in uso ({environment}) anche se il via libera era stato negato", En: "{key} {version} is in use ({environment}) although the go-ahead had been refused"},
		"notify.vuln.releases_of_app":         {It: "{count} versioni di {key} sono andate in uso senza il via libera", En: "{count} versions of {key} have gone into use without the go-ahead"},
		"notify.vuln.releases_unapproved":     {It: "{count} versioni sono appena andate in uso senza il via libera", En: "{count} versions have just gone into use without the go-ahead"},
		"notify.vuln.pipeline_key_soon":       {It: "La chiave con cui {key} manda dati a Regia scade il {until}: creane una nuova", En: "The key {key} uses to send data to Regia expires on {until}: create a new one"},
		"notify.vuln.pipeline_key_ended":      {It: "La chiave con cui {key} mandava dati a Regia è scaduta il {until}: creane una nuova", En: "The key {key} used to send data to Regia expired on {until}: create a new one"},
		"notify.vuln.security_answer":         {It: "È arrivata la risposta che avevi chiesto su {key}", En: "The answer you asked for on {key} has arrived"},
		"notify.vuln.action_checked":          {It: "Corretto: l'ultimo controllo di {key} non trova più ciò che era stato chiesto", En: "Fixed: the latest check of {key} no longer finds what was asked for"},
		"notify.vuln.action_back":             {It: "{key} era data per corretta, ma un controllo trova ancora il problema", En: "{key} was reported as fixed, but a check still finds the problem"},
		"notify.vuln.action_time":             {It: "{actor} chiede tempo fino al {until} per {key}: serve la tua risposta", En: "{actor} asks for time until {until} for {key}: your answer is needed"},
		"notify.vuln.action_granted":          {It: "Per {key} hai tempo fino al {until}", En: "You have until {until} for {key}"},
		"notify.vuln.action_refused":          {It: "Per {key} la data resta quella di prima: leggi perché", En: "The date for {key} stays as it was: read why"},
		"notify.vuln.action_closed":           {It: "{actor} ha chiuso la richiesta su {key}: non serve altro", En: "{actor} closed the request on {key}: nothing else is needed"},
		"notify.vuln":                         {It: "Vulnerabilità su {key}", En: "Vulnerabilities on {key}"},
		"notify.other":                        {It: "{kind} su {key}", En: "{kind} on {key}"},
	}
}
