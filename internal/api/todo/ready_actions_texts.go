package todo

import (
	"regia/internal/platform/i18n"
)

// Testi lato server delle azioni pronte: nella lingua di chi conferma (come in involve_team.go).
func init() {
	i18n.Register(map[string]i18n.Msg{
		"ready_action.approval": {It: "Questa modifica richiede l'approvazione di un secondo responsabile: non entrerà in vigore subito.", En: "This change needs the approval of a second owner: it will not take effect right away."},
		"ready_action.proposal": {It: "La modifica è stata proposta: entrerà in vigore quando un secondo responsabile la approva.", En: "The change has been proposed: it will take effect when a second owner approves it."},

		"ready_action.process.version":     {It: "Nasce la versione {n} del processo «{process}».", En: "Version {n} of the \"{process}\" process is created."},
		"ready_action.process.moves.one":   {It: "1 richiesta ferma in «{phase}» passa alla versione nuova.", En: "1 request waiting in \"{phase}\" moves to the new version."},
		"ready_action.process.moves.other": {It: "{n} richieste ferme in «{phase}» passano alla versione nuova.", En: "{n} requests waiting in \"{phase}\" move to the new version."},
		"ready_action.process.none":        {It: "Nessuna richiesta ferma viene spostata: restano dove sono, sulla loro versione.", En: "No waiting request is moved: they stay where they are, on their own version."},

		"ready_action.question.note":        {It: "Azione pronta: domanda nel questionario «{template}»", En: "Ready action: question in the \"{template}\" questionnaire"},
		"ready_action.question.section":     {It: "Domande", En: "Questions"},
		"ready_action.question.mandatory":   {It: "obbligatoria", En: "required"},
		"ready_action.question.optional":    {It: "facoltativa", En: "optional"},
		"ready_action.question.type.yes_no": {It: "sì o no", En: "yes or no"},
		"ready_action.question.type.text":   {It: "testo libero", En: "free text"},
		"ready_action.question.type.single": {It: "una scelta tra: {options}", En: "one choice among: {options}"},
		"ready_action.question.add":         {It: "Nel questionario «{template}», sezione «{section}», si aggiunge la domanda «{label}» ({type}, {required}).", En: "In the \"{template}\" questionnaire, section \"{section}\", the question \"{label}\" is added ({type}, {required})."},
		"ready_action.question.remove":      {It: "Dal questionario «{template}» si toglie la domanda «{label}».", En: "The question \"{label}\" is removed from the \"{template}\" questionnaire."},
		"ready_action.question.version":     {It: "Nasce la versione {n} del questionario: le valutazioni nuove la useranno.", En: "Version {n} of the questionnaire is created: new reviews will use it."},
		"ready_action.question.open.one":    {It: "1 valutazione già aperta resta sulla versione precedente.", En: "1 review already open stays on the previous version."},
		"ready_action.question.open.other":  {It: "{n} valutazioni già aperte restano sulla versione precedente.", En: "{n} reviews already open stay on the previous version."},

		"ready_action.field.note":           {It: "Azione pronta: «{field}» obbligatorio per «{phase}»", En: "Ready action: \"{field}\" required for \"{phase}\""},
		"ready_action.field.gate":           {It: "Campo obbligatorio: {field}", En: "Required field: {field}"},
		"ready_action.field.message":        {It: "Compila «{field}» per passare a «{phase}».", En: "Fill in \"{field}\" to move to \"{phase}\"."},
		"ready_action.field.sentence.one":   {It: "Per portare una richiesta in «{phase}» bisognerà compilare il campo «{field}». Il controllo si aggiunge al passaggio che entra in quella fase.", En: "To move a request to \"{phase}\" the \"{field}\" field will have to be filled in. The check is added to the step that enters that phase."},
		"ready_action.field.sentence.other": {It: "Per portare una richiesta in «{phase}» bisognerà compilare il campo «{field}». Il controllo si aggiunge ai {n} passaggi che entrano in quella fase.", En: "To move a request to \"{phase}\" the \"{field}\" field will have to be filled in. The check is added to the {n} steps that enter that phase."},

		"ready_action.back.note":     {It: "Azione pronta: passaggio da «{from}» a «{to}»", En: "Ready action: step from \"{from}\" to \"{to}\""},
		"ready_action.back.label":    {It: "Torna a {to}", En: "Back to {to}"},
		"ready_action.back.anyone":   {It: "per chiunque possa modificare la richiesta", En: "for anyone who can edit the request"},
		"ready_action.back.roles":    {It: "per chi ha uno di questi ruoli sulla richiesta: {roles}", En: "for people with one of these roles on the request: {roles}"},
		"ready_action.back.sentence": {It: "Si aggiunge il passaggio per tornare da «{from}» a «{to}», {who}.", En: "A step is added to go back from \"{from}\" to \"{to}\", {who}."},

		"ready_action.sla.all":            {It: "per tutte le applicazioni", En: "for all applications"},
		"ready_action.sla.criticality":    {It: "nelle applicazioni di criticità {c}", En: "in applications with {c} criticality"},
		"ready_action.sla.g.critical":     {It: "critica", En: "critical"},
		"ready_action.sla.g.high":         {It: "alta", En: "high"},
		"ready_action.sla.g.medium":       {It: "media", En: "medium"},
		"ready_action.sla.g.low":          {It: "bassa", En: "low"},
		"ready_action.sla.c.critical":     {It: "critica", En: "critical"},
		"ready_action.sla.c.high":         {It: "alta", En: "high"},
		"ready_action.sla.c.medium":       {It: "media", En: "medium"},
		"ready_action.sla.c.low":          {It: "bassa", En: "low"},
		"ready_action.sla.c.none":         {It: "non indicata", En: "not set"},
		"ready_action.sla.sentence":       {It: "Le vulnerabilità di gravità {severity} {where} dovranno essere corrette entro {days} giorni (prima: {before}).", En: "{severity} severity vulnerabilities {where} must be fixed within {days} days (before: {before})."},
		"ready_action.sla.changing.none":  {It: "Nessuna vulnerabilità aperta cambia scadenza.", En: "No open vulnerability changes its due date."},
		"ready_action.sla.changing.one":   {It: "1 vulnerabilità aperta cambia scadenza.", En: "1 open vulnerability changes its due date."},
		"ready_action.sla.changing.other": {It: "{n} vulnerabilità aperte cambiano scadenza.", En: "{n} open vulnerabilities change their due date."},
		"ready_action.sla.overdue":        {It: "Le vulnerabilità già scadute passano da {a} a {b}.", En: "Overdue vulnerabilities go from {a} to {b}."},

		"ready_action.regulation.sentence":             {It: "La norma «{req}» varrà anche per l'applicazione «{app}».", En: "The requirement \"{req}\" will also apply to the \"{app}\" application."},
		"ready_action.regulation.before":               {It: "Per «{app}» prima era segnata come «{status}»: la decisione cambia.", En: "For \"{app}\" it was marked \"{status}\": the decision changes."},
		"ready_action.regulation.state.not_applicable": {It: "non si applica", En: "not applicable"},
		"ready_action.regulation.state.under_review":   {It: "da valutare", En: "under review"},
		"ready_action.regulation.others.one":           {It: "L'altra decisione già presa su questa norma resta com'è.", En: "The other decision already made on this requirement stays as it is."},
		"ready_action.regulation.others.other":         {It: "Le altre {n} decisioni già prese su questa norma restano come sono.", En: "The other {n} decisions already made on this requirement stay as they are."},
	})
}
