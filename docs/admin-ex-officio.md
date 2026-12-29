# L'amministratore agisce d'ufficio

Chi amministra l'organizzazione (il ruolo «Amministratore del tenant», permesso «Amministrare l'organizzazione») **può fare tutto** in Regia, anche quello che spetterebbe a un'altra persona o a un team. Quando lo fa solo grazie a quel ruolo, l'azione è **d'ufficio**: resta scritta, con il perché, e chi doveva agire lo viene a sapere.

La regola è una sola e vale ovunque: ogni controllo che direbbe di no a una persona (ruolo sull'elemento, team o gruppo, sezione assegnata, separazione dei compiti, cancello di un passaggio, campo bloccato per fase, scheda chiusa o in approvazione, decisione in seduta, firma di una correzione) lascia passare l'amministratore.

## Firma, riesame e simulazione

Anche per una fase protetta con verifica indipendente, Admin può decidere d’ufficio motivando l’intervento. Per verificare la copertura ordinaria apri [Copertura e responsabilità](who-does-what.md) nelle schede **Ruoli** o **Gruppi**. Un altro amministratore registra il riesame delle operazioni segnalate senza sospenderne l’effetto.

Durante una [simulazione](impersonate-user.md) i comandi seguono i permessi della persona scelta. Esci con **Torna …** prima di intervenire come Admin.

## Leggere non chiede niente

Chi amministra vede sempre tutto il lavoro dell'organizzazione, comprese le richieste riservate e le Discovery degli altri, senza motivo e senza scadenza. Di una richiesta riservata o di una Discovery a cui non partecipa resta scritto che l'ha aperta. Il motivo serve solo per agire al posto di qualcuno.

Restano personali, anche per chi amministra, le conversazioni con l'assistente, le pagine private della sua memoria e le viste salvate non condivise.

## Come si vede

- **I pulsanti restano visibili** all'amministratore, invece di sparire. Accanto c'è la frase «Stai agendo d'ufficio, da amministratore, al posto di chi deve farlo» con il nome del team o della persona, per esempio «la compila il team Sicurezza: Giulia Sala».
- **La motivazione** si chiede quando l'azione scavalca qualcuno: un team, una persona, un cancello. Si scrive nel dialogo «Agisci d'ufficio» e si conferma con «Conferma d'ufficio».
- **La storia** dell'elemento la riporta: «ha deciso l'esito d'ufficio, da amministratore, al posto di … : «motivazione»».
- **L'avviso** arriva a chi avrebbe dovuto agire (non a chi agisce).
- **Il registro di audit** la segna come «Azione d'ufficio dell'amministratore» (`admin.by_admin`, con `by_admin: true`).

Chi non è amministratore e non può agire legge **chi può**, con i nomi, invece di un motivo generico.

## Dove succede più spesso

| Situazione | Cosa fa l'amministratore |
|---|---|
| Un passo di approvazione che non è suo, o una richiesta che ha chiesto lui | decide d'ufficio con la motivazione; chi avrebbe deciso riceve un avviso. In seduta la decisione resta dell'organo |
| Approvazioni che nessuno può decidere, o scadute | le trova in **Approvazioni → Approvazioni ferme**, richiamate da «Da fare»: sollecita, riassegna il passo o decide d'ufficio |
| Un passaggio di fase riservato a un ruolo che non ha, o con un cancello non superato | lo forza con la motivazione; i controlli non superati restano elencati nella storia |
| Un cancello di fase del progetto chiuso | lo scavalca d'ufficio con la motivazione |
| Una valutazione di un altro team | compila il questionario, assegna le sezioni, cambia le prescrizioni, decide l'esito (la motivazione è obbligatoria per l'esito) |
| Una scheda chiusa o in approvazione, un dato bloccato dopo una fase | lo modifica d'ufficio; per il dato bloccato la motivazione è obbligatoria ogni volta e restano scritti il valore di prima e quello nuovo |
| Una nuova baseline senza change request | la crea d'ufficio |
| Una correzione DevSecOps da firmare | firma o respinge al posto della sicurezza |
| Sedute di governance | registra la decisione, approva o corregge il verbale |
| Cose proprie che di norma decide un altro | il proprio timesheet, la propria evidenza, il proprio accesso in una revisione: d'ufficio, e resta scritto |
| Il commento o la proposta di un'altra persona | lo modifica, la ritira |

## Cosa non cambia

- **Per gli altri la regola non si allenta.** La separazione dei compiti, i ruoli e i cancelli valgono come prima per chi non amministra.
- **Le operazioni sensibili chiedono una sessione.** Persone, ruoli, integrazioni e token si cambiano dall'interfaccia, non con un token API: vedi [API per le integrazioni](api.md#cosa-un-token-non-può-fare).
- **Le regole automatiche e i token di servizio non agiscono d'ufficio:** d'ufficio agisce solo una persona.
- **Nessuno dà diritti che non ha.** Chi amministra può dare o togliere solo ruoli i cui permessi ha anche lui: vedi [Identità aziendale](corporate-identity.md).

## Domande dell'auditor

- **Chi ha scavalcato chi?** Registro di audit, filtro per l'azione «Azione d'ufficio dell'amministratore»: chi, quando, su che cosa, al posto di chi e perché.
- **Sulla singola richiesta** la storia dice lo stesso, nella riga dell'azione.
