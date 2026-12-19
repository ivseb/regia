package i18n

func init() {
	Register(map[string]Msg{
		"programs.verify":     {It: "Prima di chiudere il bug, attendi la conferma di tutte le persone incaricate della verifica.", En: "Wait for all assigned reviewers to confirm the fix before closing this bug."},
		"programs.soon":       {It: "Una riserva di collaudo è in scadenza. Controlla i tuoi programmi.", En: "An acceptance condition is due soon. Check your programmes."},
		"programs.today":      {It: "Una riserva di collaudo scade oggi. Controlla i tuoi programmi.", En: "An acceptance condition is due today. Check your programmes."},
		"programs.late":       {It: "Una riserva di collaudo è scaduta. È richiesto un intervento.", En: "An acceptance condition is overdue. Action is needed."},
		"programs.notice":     {It: "Ci sono aggiornamenti nei tuoi programmi.", En: "There are updates in your programmes."},
		"programs.condition":  {It: "Riserve di collaudo", En: "Acceptance conditions"},
		"programs.gap":        {It: "Verifica le firme obbligatorie, la copertura e le scadenze del piano di collaudo.", En: "Check required signatures, coverage and deadlines in the acceptance plan."},
		"programs.clear":      {It: "Tutte le firme obbligatorie sono valide.", En: "All required signatures are valid."},
		"programs.residual":   {It: "Firme valide con riserve aperte.", En: "Valid signatures with open conditions."},
		"programs.invalid":    {It: "Controlla i dati, le assegnazioni e le scadenze prima di continuare.", En: "Check the details, assignments and deadlines before continuing."},
		"programs.change":     {It: "Spiega il motivo della modifica.", En: "Explain the reason for this change."},
		"programs.pending":    {It: "Ci sono ancora verifiche aperte. Assegna un responsabile prima di continuare.", En: "Checks are still pending. Assign an owner before continuing."},
		"programs.conditions": {It: "Controlla gli esiti e le riserve prima di chiedere la firma.", En: "Check the results and outstanding conditions before requesting approval."},
	})
}
