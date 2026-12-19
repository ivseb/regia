package i18n

func init() {
	Register(map[string]Msg{
		"areas.verify":     {It: "Prima di chiudere il bug, attendi la conferma di tutte le persone incaricate della verifica.", En: "Wait for all assigned reviewers to confirm the fix before closing this bug."},
		"areas.soon":       {It: "Una riserva di collaudo è in scadenza. Controlla le tue aree.", En: "An acceptance condition is due soon. Check your work areas."},
		"areas.today":      {It: "Una riserva di collaudo scade oggi. Controlla le tue aree.", En: "An acceptance condition is due today. Check your work areas."},
		"areas.late":       {It: "Una riserva di collaudo è scaduta. È richiesto un intervento.", En: "An acceptance condition is overdue. Action is needed."},
		"areas.notice":     {It: "Ci sono aggiornamenti nelle tue aree di lavoro.", En: "There are updates in your work areas."},
		"areas.condition":  {It: "Riserve di collaudo", En: "Acceptance conditions"},
		"areas.gap":        {It: "Verifica le firme obbligatorie, la copertura e le scadenze del piano di collaudo.", En: "Check required signatures, coverage and deadlines in the acceptance plan."},
		"areas.clear":      {It: "Tutte le firme obbligatorie sono valide.", En: "All required signatures are valid."},
		"areas.residual":   {It: "Firme valide con riserve aperte.", En: "Valid signatures with open conditions."},
		"areas.invalid":    {It: "Controlla i dati, le assegnazioni e le scadenze prima di continuare.", En: "Check the details, assignments and deadlines before continuing."},
		"areas.change":     {It: "Spiega il motivo della modifica.", En: "Explain the reason for this change."},
		"areas.pending":    {It: "Ci sono ancora verifiche aperte. Assegna un responsabile prima di continuare.", En: "Checks are still pending. Assign an owner before continuing."},
		"areas.conditions": {It: "Controlla gli esiti e le riserve prima di chiedere la firma.", En: "Check the results and outstanding conditions before requesting approval."},
	})
}
