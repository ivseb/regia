package continuity

// Le colonne dei minuti sono interi a 32 bit; il modello e le risposte usano int.

// intOf converte una colonna a 32 bit nel tipo del modello.
func intOf(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

// int32Of converte un valore verso la colonna. Va usata solo su valori già controllati:
// i minuti dichiarati dall'utente passano da checkMinutes (fino a 5256000), la versione
// della configurazione e le altre quantità arrivano dal database.
func int32Of(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}
