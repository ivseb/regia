package core

// Brief è l'attore senza la lettura per tipo: serve a mostrare «in breve» (chiave, titolo, stato) i
// collegati di una scheda che l'attore legge, anche quando non ne apre il dettaglio. La riservatezza e
// gli spazi riservati valgono come sempre.
func (a Actor) Brief() Actor {
	a.Person = false
	return a
}
