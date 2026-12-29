package i18n

func init() {
	Register(map[string]Msg{
		"discovery.talk.title":                  {It: "Risposte di {name} · {day}", En: "Answers from {name} · {day}"},
		"discovery.talk.topic":                  {It: "Altre decisioni", En: "Other decisions"},
		"discovery.talk.said":                   {It: "Parole sue: «{text}»", En: "In their words: “{text}”"},
		"discovery.talk.who":                    {It: "(lo dice {name})", En: "(according to {name})"},
		"discovery.talk.decide":                 {It: "Deciso. {about} {text}", En: "Decided. {about} {text}"},
		"discovery.talk.answer":                 {It: "Risposta. {about} {text} {who}", En: "Answer. {about} {text} {who}"},
		"discovery.talk.confirm":                {It: "Confermato. {about} {text}", En: "Confirmed. {about} {text}"},
		"discovery.talk.reject":                 {It: "Non è vero. {about} {text}", En: "Not true. {about} {text}"},
		"discovery.talk.unneeded":               {It: "Non serve più saperlo. {about} {text}", En: "No longer needed. {about} {text}"},
		"discovery.talk.correct":                {It: "Corretto. Prima: «{about}» Adesso: {text}", En: "Corrected. Before: “{about}” Now: {text}"},
		"discovery.talk.ask":                    {It: "Resta da chiedere. {text} {about}", En: "Still to ask. {text} {about}"},
		"discovery.talk.note":                   {It: "Da sapere. {text}", En: "Good to know. {text}"},
		"discovery.document.why":                {It: "Perché.", En: "Why."},
		"discovery.document.asked":              {It: "Che cosa si chiede.", En: "What is asked for."},
		"discovery.document.beyond":             {It: "Che cosa serve oltre a questo.", En: "What else is needed."},
		"discovery.document.inside":             {It: "Dentro", En: "Included"},
		"discovery.document.outside":            {It: "Fuori, per ora", En: "Left out, for now"},
		"discovery.document.times.topic":        {It: "Che cosa", En: "What"},
		"discovery.document.times.known":        {It: "Che cosa sappiamo", En: "What we know"},
		"discovery.document.times.missing":      {It: "Che cosa manca", En: "What is missing"},
		"discovery.document.decide.question":    {It: "Domanda", En: "Question"},
		"discovery.document.decide.who":         {It: "A chi", En: "Who decides"},
		"discovery.document.goals.measure":      {It: "Misura", En: "Measure"},
		"discovery.document.goals.today":        {It: "Oggi", En: "Today"},
		"discovery.document.goals.target":       {It: "Obiettivo", En: "Target"},
		"discovery.document.part.summary":       {It: "In breve", En: "In brief"},
		"discovery.document.part.scope":         {It: "Che cosa si chiede", En: "What is asked for"},
		"discovery.document.part.apps":          {It: "Applicazioni toccate", En: "Applications affected"},
		"discovery.document.part.areas":         {It: "Aree coinvolte", En: "Areas involved"},
		"discovery.document.part.settled":       {It: "Che cosa è già fermo", En: "What is already settled"},
		"discovery.document.part.times":         {It: "Tempi e costi, come ordine di grandezza", En: "Time and cost, order of magnitude"},
		"discovery.document.part.decide":        {It: "Da decidere prima di mandarla", En: "To decide before sending it"},
		"discovery.document.part.later":         {It: "Da chiarire poi, nel progetto", En: "To clarify later, in the project"},
		"discovery.document.part.goals":         {It: "Che cosa ci aspettiamo", En: "What we expect"},
		"discovery.document.effect.new":         {It: "da creare", En: "to be created"},
		"discovery.document.effect.change":      {It: "da cambiare", En: "to be changed"},
		"discovery.document.effect.same":        {It: "resta com’è", En: "stays as it is"},
		"discovery.document.effect.unsure":      {It: "da capire", En: "to be understood"},
		"validation.discovery.document_picture": {It: "Prima aggiorna il quadro: il documento nasce da lì.", En: "Update the picture first: the document is written from it."},
		"validation.discovery.document_parts":   {It: "Il documento ha già troppe parti: togline una.", En: "The document already has too many parts: remove one."},
		"validation.discovery.document_text":    {It: "Scrivi il testo della parte, in 6.000 caratteri al massimo.", En: "Write the text of this part, up to 6,000 characters."},
		"validation.discovery.document_app":     {It: "Indica l’applicazione e che cosa le succede.", En: "Name the application and what happens to it."},
		"validation.discovery.document_apps":    {It: "Il documento ha già troppe applicazioni: togline una.", En: "The document already has too many applications: remove one."},
		"validation.discovery.document_long":    {It: "Il testo è troppo lungo per una richiesta: accorcia qualche parte.", En: "The text is too long for a request: shorten a few parts."},
		"validation.discovery.attach_private":   {It: "Questa richiesta è riservata, o sta in uno spazio ad accesso ristretto: il suo testo non può entrare in una Discovery.", En: "This request is confidential, or sits in a space with restricted access: its text cannot enter a Discovery."},
		"validation.discovery.attach_closed":    {It: "Questa richiesta è già stata valutata o chiusa: il suo testo non si cambia più.", En: "This request has already been assessed or closed: its text no longer changes."},
	})
}

// Nomi dei ruoli di sistema che valgono su una Discovery (rbac.DiscoveryRoles).
func init() {
	for it, en := range map[string]string{
		"Lettore della Discovery":      "Discovery reader",
		"Redattore della Discovery":    "Discovery editor",
		"Chi pubblica dalla Discovery": "Discovery publisher",
	} {
		if _, ok := namesEn[it]; !ok {
			namesEn[it] = en
		}
	}
}
