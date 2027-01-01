# Avvisi del browser

Guida per chi li usa e per la rete: [Avvisi sul computer e sul telefono](../device-alerts.md).

## Il giro

- **La coda.** Il trigger `enqueue_push` su `notifications` aggiunge a `outbox_events` un evento `notification.push`, se l'organizzazione li ha accesi (`tenant_push`) e la persona ha almeno un dispositivo (`push_devices`). Sta nel database perché le notifiche nascono da molte query e da qualche funzione SQL.
- **L'invio.** `notify.Pusher` prende gli eventi ogni `REGIA_PUSH_INTERVAL`. Prima di spedire ricontrolla che la persona possa ancora leggere l'elemento, che non abbia già letto la notifica e che voglia quel tipo. Dopo un errore temporaneo riprova ogni avviso che nessun dispositivo ha ricevuto, compresi quelli non ancora tentati. Anche se più avvisi viaggiano in un solo riepilogo, ciascuno conserva il proprio limite di tentativi. Un servizio che non risponde si salta per il resto del giro.
- **La consegna.** `internal/platform/webpush` cifra (RFC 8291) e firma (RFC 8292) con la sola libreria standard. L'indirizzo lo manda il browser di chi è entrato, quindi si accettano solo i servizi dell'elenco `webpush.Services`.
- **La chiave.** Nasce da quella applicativa (`keys/secrets.key`), senza conservarne un'altra. Se quella cambia, i browser si iscrivono da capo alla prima apertura.
- **La revoca.** Prima di collegarsi, il browser confronta gli identificativi in `regia.alerts` con i dispositivi della persona per l’organizzazione attiva. Se manca un dispositivo già registrato, memorizza la revoca per quella organizzazione. Solo una nuova attivazione dal profilo può registrarlo di nuovo.
- **Con Regia aperta.** `useBrowserAlerts` legge `GET /api/v1/me/alerts` a ogni evento dal vivo e passa le novità al service worker. Dove il dispositivo è collegato al servizio del browser non fa niente, per non avvisare due volte.
- **`web/public/sw.js`** mostra gli avvisi e apre la pagina al clic. Non conserva pagine né dati.

## Testi e preferenze

`notify.PushText` sceglie la frase dal tipo e, dove cambia il senso, dall'evento (`outcomes`): mai titoli, codici o nomi. Un tipo nuovo ha bisogno di una frase in `texts_push.go` e di un gruppo in `groups.go`; senza, vale «Hai un nuovo avviso».

`notification_prefs` tiene solo le scelte diverse da quella di partenza: `push_on_kinds` e `push_off_kinds`.

## API

- `GET /api/v1/me/alerts`: gli avvisi nuovi e non letti, già scritti.
- `GET`, `PUT /api/v1/me/devices`; `DELETE /api/v1/me/devices/{id}`; `POST /api/v1/me/devices/{id}/test`. Chi sta simulando un'altra persona non le usa per scrivere.
- `GET`, `PUT /api/v1/tenant/browser-notifications`; `POST …/check` prova la rete. Solo chi amministra.
- In `/api/v1/me/notification-prefs` ogni tipo ha anche `push` e `group`.

## Prove

- `internal/platform/webpush`: l'esempio pubblicato nella RFC, l'elenco dei servizi, le risposte.
- `internal/itest/collab_browser_notifications_test.go`: dalla notifica al dispositivo, con un servizio finto che decifra.
- `web/e2e/access/browser-alerts.spec.ts`: attivazione, avviso, clic, uscita, impostazione.
