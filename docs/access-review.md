# Revisione degli accessi

Guida per chi gestisce la sicurezza (CISO, responsabile degli accessi), per gli owner delle applicazioni e per l'auditor.

A intervalli regolari chi è responsabile conferma o revoca gli accessi:
- **a Regia**: ruoli, gruppi ed esterni di questa organizzazione;
- **alle applicazioni del catalogo**: i conti e i ruoli che ogni applicazione conosce, importati da CSV o dall'API.

Alla chiusura l'esito diventa un'evidenza della conformità, e la campagna resta nello storico per l'auditor.

Si trova in **Configurazione → Accesso e sicurezza → Revisione degli accessi**. I revisori trovano le loro voci in **Da fare** e in **Le mie revisioni**.

![Una campagna di revisione degli accessi: scadenza, avanzamento, decisioni e le voci da confermare o revocare](img/access-review.webp)

## Chi fa che cosa

- **Gestire le revisioni degli accessi** (`access.review`) crea, lancia e chiude le campagne, importa i conti e applica le revoche. Lo dà il ruolo di sistema «Responsabile degli accessi»; l'amministratore ce l'ha già.
- **Il revisore** non ha bisogno di permessi: vede solo le voci che gli sono assegnate.
- **L'auditor** (chi legge il registro di audit) vede campagne, voci, conti e storico, senza cambiare nulla.
- **La conformità** (chi vede o gestisce la conformità) vede campagne e voci, senza cambiare nulla: l'esito diventa un'evidenza dei suoi controlli. I conti delle applicazioni no.
- Chi non lancia le campagne legge nella pagina chi lo fa e a chi chiedere il ruolo ([Chi fa cosa](who-does-what.md)).
- **Inviare i conti delle applicazioni** (`access.import`) è il permesso per i token API delle pipeline e dei connettori che mandano i conti.

## Le regole

- **Nessuno toglie ciò che non potrebbe dare.** Una revoca segue le regole di sempre (vedi [Identità aziendale](corporate-identity.md)).
  - Se il revisore ha i permessi del ruolo o del gruppo, la revoca si applica subito.
  - Altrimenti resta **«da applicare»**: chi gestisce la campagna riceve un avviso e la applica, sempre con le stesse regole.
- **Nessuno rivede i propri accessi.** Se il revisore scelto è la persona stessa, la voce passa a chi lancia la campagna.
- **I gruppi governati dall'IdP li decide l'IdP.** Revocare un'appartenenza a un gruppo mappato su un gruppo dell'IdP non cambia nulla in Regia: diventa una segnalazione **«da fare nell'IdP»**.
  - La segnalazione si chiude da sola quando l'IdP toglie la persona dal gruppo.
  - Altrimenti la si segna eseguita con una nota.
- **Revocare un esterno vuol dire sospenderlo.** È la sospensione unica, con fonte «amministratore»: l'IdP non la annulla.
- **Una revoca su un'applicazione è una richiesta.** Regia non tocca le applicazioni:
  - la revoca si verifica da sola al primo import in cui il conto o il ruolo non c'è più;
  - oppure la si segna eseguita con una nota, per esempio il numero del ticket.

## Campagna su Regia

1. **Nuova campagna → Accessi a Regia.** Scegli le voci:
   - **ruoli dati alle persone**;
   - **appartenenze ai gruppi**;
   - **ruoli dati ai gruppi**, che valgono per tutti i membri;
   - **esterni**: le persone senza ruoli propri, che vedono solo dove hanno un ruolo sugli elementi.
2. Scegli scadenza, promemoria e il **revisore predefinito**. Nella bozza puoi scegliere un revisore per gruppo e uno per gli esterni.
3. **Alla chiusura, le voci non decise** si mantengono oppure si revocano. Si decide prima del lancio, e si può cambiare finché la campagna è aperta.
4. **Lancia la campagna.** Regia fotografa le voci e avvisa i revisori. Ogni voce mostra quello che serve per decidere:
   - email e ultimo accesso;
   - «inattivo da oltre 90 giorni»;
   - ruolo privilegiato;
   - gruppo governato dall'IdP;
   - scadenza già impostata.

## Campagna sulle applicazioni

1. **Importa i conti** dalla scheda dell'applicazione: **Accessi alle applicazioni** → l'applicazione → **Importa i conti**.
   - Il CSV ha l'intestazione e usa «;» o «,» come separatore.
   - Colonne: `utente`, `email`, `nome`, `ruoli` (separati da «|»), `privilegiato`, `ultimo_accesso`. Vanno bene anche le intestazioni inglesi: `account`, `email`, `name`, `roles`, `privileged`, `last_login`.
   - Modalità **completa**, quella predefinita: chi manca dal file risulta rimosso.
   - Modalità **solo aggiunte e modifiche**: chi manca resta com'è.
   - Il conto si collega alla persona di Regia con la stessa email. Risaltano i conti di **persone sospese in Regia** e quelli **non riconosciuti**.
   - I conti si cercano per nome, email, ruolo o persona. **Da guardare** tiene solo i privilegiati, quelli di persone sospese, i non riconosciuti, gli inattivi o quelli con una revoca richiesta; **Ordina per** li mette per nome o per ultimo accesso. Chi non è mai entrato resta in fondo.
2. **Nuova campagna → Accessi alle applicazioni** e scegli le applicazioni. Ogni conto con ogni ruolo diventa una voce.
3. Rivede il **responsabile del team owner** dell'applicazione (Architettura → applicazione → team owner). Per le applicazioni senza owner vale il revisore predefinito.

Dall'API, con un token che ha `access.import`:

```
POST /api/v1/access/applications/APP-12/accounts
Content-Type: application/json

{"mode": "full", "accounts": [
  {"account": "mrossi", "email": "mario.rossi@example.com", "name": "Mario Rossi",
   "roles": ["operatore", "admin"], "privileged": true, "last_login_at": "2026-11-02T08:00:00Z"}
]}
```

Lo stesso indirizzo accetta anche un CSV, nel corpo (`Content-Type: text/csv`) o come file `file` in `multipart/form-data`. L'applicazione si indica con la chiave (APP-12), il codice o l'identificativo.

## Promemoria e chiusura

- **Promemoria:** i revisori ricevono un promemoria ogni N giorni (7 di default), e ogni giorno negli ultimi due prima della scadenza.
- **Scadenza passata:** se la campagna scade con voci aperte, chi l'ha lanciata riceve un avviso.
- **Riassegnare:** chi gestisce la campagna riassegna le voci, filtra quelle **senza revisore** e applica le revoche rimaste da applicare.
- **Chiudi la campagna.** Le voci non decise si mantengono o si revocano secondo la regola. Poi si registra l'**evidenza automatica** della conformità.
  - L'evidenza è una per campagna su Regia, e una per applicazione nelle campagne sulle applicazioni, legata all'applicazione.
  - Il collettore è `iam.access_review`. I controlli iscritti a quel collettore la ricevono da soli; altri si possono indicare alla creazione della campagna.
  - Il fatto `access_review_days` delle regole di efficacia dei controlli parte da qui.
- **Dopo la chiusura** la campagna non cambia più. Le revoche già decise seguono il loro corso: applicazione, IdP, import.
- **Esporta CSV** dà una riga per voce, con la decisione, chi l'ha presa, la nota e l'esito.

## Scadenze degli accessi

Nella scheda del membro (Organizzazione → Persone) si imposta la scadenza:
- **dell'accesso all'organizzazione**: dopo la data la persona non entra più e i suoi token API smettono di valere. La si può mettere anche nell'invito, per un consulente o un fornitore;
- **di un ruolo** dato direttamente (link «scadenza» accanto al ruolo);
- **di un'appartenenza manuale a un gruppo.** Nei gruppi governati dall'IdP no: lì decide l'IdP.

Valgono queste regole:
- alla scadenza ruoli e gruppi si tolgono da soli, con la voce `access.expired` nel registro di audit;
- sette giorni prima la persona e chi ha impostato la scadenza ricevono un avviso;
- deve restare almeno un amministratore attivo senza alcuna scadenza;
- nessuno mette una scadenza al proprio accesso.

**Revisione degli accessi → In scadenza** elenca gli accessi che scadono nei prossimi 60 giorni.

## Domande dell'auditor

- **Chi ha confermato o revocato che cosa, e quando:** la campagna (o il suo CSV) ha decisione, revisore, nota ed esito di ogni voce. Le voci decise alla chiusura per regola sono segnate.
- **La revoca è stata eseguita?**
  - Esiti chiusi: «Tolto in Regia», «Fatto nell'IdP» (verificato o con nota), «Verificato dall'import», «Segnato eseguito» (con la nota).
  - Esiti ancora aperti: «Da applicare», «Da fare nell'IdP», «Richiesto all'applicazione».
- **Che cosa è cambiato nei conti di un'applicazione:** la scheda dell'applicazione, vista **Storico**, mostra conti comparsi, spariti, ruoli aggiunti e tolti a ogni import, e le revoche richieste, verificate o eseguite.
- **Registro di audit:**
  - campagne: `access.campaign.*`;
  - decisioni, applicazioni e riassegnazioni: `access.item.*`;
  - import dei conti: `access.accounts.import`;
  - scadenze: `member.expiry`, `role.expiry`, `group.member_expiry`, `access.expired`.

  Le revoche applicate in Regia hanno le voci di sempre (`role.unassign`, `group.member_remove`, `member.suspend`) con `via: access_review` e la campagna.
