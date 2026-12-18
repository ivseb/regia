// Package notify genera le notifiche in-app (e, se configurate, le email) nella stessa
// transazione dell'evento che le causa: o si salvano entrambi o nessuno.
//
// Regole comuni a tutti gli eventi:
//   - chi compie l'azione non notifica sé stesso;
//   - si notifica solo chi può leggere l'elemento (mai un titolo a chi non lo vede);
//   - le preferenze della persona possono silenziare un tipo di evento in app o per email
//     (tranne KindOrg, gli avvisi dell'organizzazione: in app sono sempre obbligatori).
//
// Gli osservatori di un elemento sono: chi lo segue esplicitamente, il segnalatore e gli
// stakeholder (anche tramite gruppo), tolti quelli che hanno scelto di non seguirlo
// (riga di watchers con muted = true). Il pacchetto non dipende dal motore: lavora
// sulle tabelle, dentro una transazione già legata al tenant.
//
// Non importa i moduli né internal/api e non contiene codice di un solo modulo: ciò che serve a
// tutti i moduli sta qui, il resto nei moduli.
package notify
