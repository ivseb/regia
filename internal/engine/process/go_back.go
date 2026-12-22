package process

// Tornare indietro e passaggi importanti.
//
//   - Conferma: i passaggi che avviano il lavoro, chiudono senza ritorno, annullano o respingono
//     chiedono conferma nell'interfaccia, con una frase su cosa succede. Il processo lo dice con
//     «confirm» sul passaggio; senza, il motore lo ricava dalla fase di arrivo: un annullamento, o una
//     fase finale da cui il processo non fa uscire. I passaggi che si annullano con un altro passaggio
//     (una storia chiusa che si riapre) non disturbano.
//   - Ritorno alla fase precedente: un passaggio con «back» (per esempio «Riprendi» da Sospesa) porta
//     alla fase da cui l'elemento era entrato in quella attuale, non a una fase fissa. La fase scritta
//     nel passaggio resta di riserva, per gli elementi senza storia o se quella fase non c'è più.

// Valori di Transition.Confirm.
const (
	ConfirmStart  = "start"
	ConfirmClose  = "close"
	ConfirmCancel = "cancel"
	ConfirmReject = "reject"
	ConfirmNone   = "none"
)

// ValidConfirm dice se il valore è una conferma ammessa quando si torna indietro di fase.
func ValidConfirm(v string) bool {
	switch v {
	case "", ConfirmStart, ConfirmClose, ConfirmCancel, ConfirmReject, ConfirmNone:
		return true
	}
	return false
}
