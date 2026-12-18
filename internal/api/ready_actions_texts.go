package api

import "regia/internal/platform/i18n"

// Testi lato server delle azioni pronte: nella lingua di chi conferma (come in involve_team.go).
func init() {
	i18n.Register(map[string]i18n.Msg{
		"azione.approvazione": {It: "Questa modifica richiede l'approvazione di un secondo responsabile: non entrerà in vigore subito.", En: "This change needs the approval of a second owner: it will not take effect right away."},
		"azione.proposta":     {It: "La modifica è stata proposta: entrerà in vigore quando un secondo responsabile la approva.", En: "The change has been proposed: it will take effect when a second owner approves it."},

		"azione.processo.versione":     {It: "Nasce la versione {n} del processo «{process}».", En: "Version {n} of the \"{process}\" process is created."},
		"azione.processo.sposta.one":   {It: "1 richiesta ferma in «{phase}» passa alla versione nuova.", En: "1 request waiting in \"{phase}\" moves to the new version."},
		"azione.processo.sposta.other": {It: "{n} richieste ferme in «{phase}» passano alla versione nuova.", En: "{n} requests waiting in \"{phase}\" move to the new version."},
		"azione.processo.nessuno":      {It: "Nessuna richiesta ferma viene spostata: restano dove sono, sulla loro versione.", En: "No waiting request is moved: they stay where they are, on their own version."},

		"azione.domanda.note":         {It: "Azione pronta: domanda nel questionario «{template}»", En: "Ready action: question in the \"{template}\" questionnaire"},
		"azione.domanda.sezione":      {It: "Domande", En: "Questions"},
		"azione.domanda.obbligatoria": {It: "obbligatoria", En: "required"},
		"azione.domanda.facoltativa":  {It: "facoltativa", En: "optional"},
		"azione.domanda.tipo.yes_no":  {It: "sì o no", En: "yes or no"},
		"azione.domanda.tipo.text":    {It: "testo libero", En: "free text"},
		"azione.domanda.tipo.single":  {It: "una scelta tra: {options}", En: "one choice among: {options}"},
		"azione.domanda.add":          {It: "Nel questionario «{template}», sezione «{section}», si aggiunge la domanda «{label}» ({type}, {required}).", En: "In the \"{template}\" questionnaire, section \"{section}\", the question \"{label}\" is added ({type}, {required})."},
		"azione.domanda.remove":       {It: "Dal questionario «{template}» si toglie la domanda «{label}».", En: "The question \"{label}\" is removed from the \"{template}\" questionnaire."},
		"azione.domanda.versione":     {It: "Nasce la versione {n} del questionario: le valutazioni nuove la useranno.", En: "Version {n} of the questionnaire is created: new reviews will use it."},
		"azione.domanda.aperte.one":   {It: "1 valutazione già aperta resta sulla versione precedente.", En: "1 review already open stays on the previous version."},
		"azione.domanda.aperte.other": {It: "{n} valutazioni già aperte restano sulla versione precedente.", En: "{n} reviews already open stay on the previous version."},

		"azione.campo.note":        {It: "Azione pronta: «{field}» obbligatorio per «{phase}»", En: "Ready action: \"{field}\" required for \"{phase}\""},
		"azione.campo.gate":        {It: "Campo obbligatorio: {field}", En: "Required field: {field}"},
		"azione.campo.messaggio":   {It: "Compila «{field}» per passare a «{phase}».", En: "Fill in \"{field}\" to move to \"{phase}\"."},
		"azione.campo.frase.one":   {It: "Per portare una richiesta in «{phase}» bisognerà compilare il campo «{field}». Il controllo si aggiunge al passaggio che entra in quella fase.", En: "To move a request to \"{phase}\" the \"{field}\" field will have to be filled in. The check is added to the step that enters that phase."},
		"azione.campo.frase.other": {It: "Per portare una richiesta in «{phase}» bisognerà compilare il campo «{field}». Il controllo si aggiunge ai {n} passaggi che entrano in quella fase.", En: "To move a request to \"{phase}\" the \"{field}\" field will have to be filled in. The check is added to the {n} steps that enter that phase."},

		"azione.indietro.note":      {It: "Azione pronta: passaggio da «{from}» a «{to}»", En: "Ready action: step from \"{from}\" to \"{to}\""},
		"azione.indietro.etichetta": {It: "Torna a {to}", En: "Back to {to}"},
		"azione.indietro.chiunque":  {It: "per chiunque possa modificare la richiesta", En: "for anyone who can edit the request"},
		"azione.indietro.ruoli":     {It: "per chi ha uno di questi ruoli sulla richiesta: {roles}", En: "for people with one of these roles on the request: {roles}"},
		"azione.indietro.frase":     {It: "Si aggiunge il passaggio per tornare da «{from}» a «{to}», {who}.", En: "A step is added to go back from \"{from}\" to \"{to}\", {who}."},

		"azione.sla.tutte":          {It: "per tutte le applicazioni", En: "for all applications"},
		"azione.sla.criticita":      {It: "nelle applicazioni di criticità {c}", En: "in applications with {c} criticality"},
		"azione.sla.g.critical":     {It: "critica", En: "critical"},
		"azione.sla.g.high":         {It: "alta", En: "high"},
		"azione.sla.g.medium":       {It: "media", En: "medium"},
		"azione.sla.g.low":          {It: "bassa", En: "low"},
		"azione.sla.c.critical":     {It: "critica", En: "critical"},
		"azione.sla.c.high":         {It: "alta", En: "high"},
		"azione.sla.c.medium":       {It: "media", En: "medium"},
		"azione.sla.c.low":          {It: "bassa", En: "low"},
		"azione.sla.c.none":         {It: "non indicata", En: "not set"},
		"azione.sla.frase":          {It: "Le vulnerabilità di gravità {severity} {where} dovranno essere corrette entro {days} giorni (prima: {before}).", En: "{severity} severity vulnerabilities {where} must be fixed within {days} days (before: {before})."},
		"azione.sla.cambiano.none":  {It: "Nessuna vulnerabilità aperta cambia scadenza.", En: "No open vulnerability changes its due date."},
		"azione.sla.cambiano.one":   {It: "1 vulnerabilità aperta cambia scadenza.", En: "1 open vulnerability changes its due date."},
		"azione.sla.cambiano.other": {It: "{n} vulnerabilità aperte cambiano scadenza.", En: "{n} open vulnerabilities change their due date."},
		"azione.sla.scadute":        {It: "Le vulnerabilità già scadute passano da {a} a {b}.", En: "Overdue vulnerabilities go from {a} to {b}."},

		"azione.norma.frase":                {It: "La norma «{req}» varrà anche per l'applicazione «{app}».", En: "The requirement \"{req}\" will also apply to the \"{app}\" application."},
		"azione.norma.prima":                {It: "Per «{app}» prima era segnata come «{status}»: la decisione cambia.", En: "For \"{app}\" it was marked \"{status}\": the decision changes."},
		"azione.norma.stato.not_applicable": {It: "non si applica", En: "not applicable"},
		"azione.norma.stato.under_review":   {It: "da valutare", En: "under review"},
		"azione.norma.altre.one":            {It: "L'altra decisione già presa su questa norma resta com'è.", En: "The other decision already made on this requirement stays as it is."},
		"azione.norma.altre.other":          {It: "Le altre {n} decisioni già prese su questa norma restano come sono.", En: "The other {n} decisions already made on this requirement stay as they are."},
	})
}
