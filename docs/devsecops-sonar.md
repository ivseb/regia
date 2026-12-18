# Connettore SonarQube (in sola lettura)

SonarQube analizza il codice: bug, vulnerabilità, security hotspot, code smell, copertura dei test, duplicazioni. Per ogni progetto calcola un **quality gate**, superato o no. Regia legge lo stato del quality gate e le metriche principali dei progetti Sonar associati alle applicazioni e li usa in tre posti:
- nella scheda dell'applicazione, riquadro **Qualità del codice**;
- nelle condizioni dei processi e del gate, con i fatti `sonar_*`;
- nel gate di rilascio, con la regola **Qualità del codice**.

Funziona con **SonarQube Server** (dalla 9.9) e con **SonarQube Cloud** (ex SonarCloud).

**Regia non scrive mai su Sonar:** fa solo richieste GET alla Web API pubblica.

Dove: **Configurazione → Integrazioni → SonarQube**. Serve il permesso «Amministrare l'organizzazione».

## 1. Cosa legge, e cosa no

| Chiamata della Web API | Perché |
|---|---|
| `api/authentication/validate` | il token è valido? (prova di connessione) |
| `api/server/version` | la versione, solo su SonarQube Server (prova di connessione) |
| `api/components/search?qualifiers=TRK` | l'elenco dei progetti visibili al token (con `organization` su Cloud) |
| `api/project_branches/list` | il ramo principale e la data dell'ultima analisi |
| `api/components/show` | la data dell'ultima analisi, se i rami non si leggono |
| `api/qualitygates/project_status` | lo stato del quality gate con le condizioni |
| `api/measures/component` | le metriche principali |

Le metriche lette:
- bug, vulnerabilità, security hotspot da rivedere, code smell;
- copertura e righe duplicate (%), righe di codice;
- rating di affidabilità, sicurezza, manutenibilità e revisione della sicurezza (A–E).

**Non legge:** le singole issue, i singoli hotspot, il codice sorgente, la storia delle analisi. Regia tiene **solo l'ultima lettura** di ogni progetto: lo storico resta in Sonar.

**Le vulnerabilità di Sonar non entrano nel registro delle vulnerabilità** di Regia (quello con SLA, eccezioni e scadenze): sono un numero nella scheda e un fatto per le condizioni.

## 2. L'accesso a Sonar

1. In Sonar crea un **utente tecnico** (su SonarQube Cloud: membro dell'organizzazione).
2. Dagli il solo permesso **Browse** sui progetti che Regia deve leggere. Regia non può verificare che il token non abbia altri permessi: per questo serve un utente dedicato.
3. Con quell'utente crea un **token utente** in **My Account → Security**. Un token di progetto non basta per l'elenco dei progetti.
4. Incolla il token in Regia. È cifrato con la chiave applicativa, non torna mai indietro e non compare nei log né nei messaggi di errore.

Regia manda il token come `Authorization: Bearer`, il modo di SonarQube Cloud e di SonarQube Server dalla 10.0. Se il server lo rifiuta, riprova una volta con il token come utente di Basic, il modo delle 9.x; la prova di connessione lo dice.

## 3. Configurarlo in Regia

| Campo | Predefinito | Note |
|---|---|---|
| Indirizzo di Sonar | — | quello che apri nel browser: `https://sonar.azienda.it`, `https://sonar.azienda.it/sonar`, `https://sonarcloud.io`. Senza `/api` |
| Organizzazione Sonar | — | **solo SonarQube Cloud**, ed è obbligatoria: la chiave dell'organizzazione. Con SonarQube Server resta vuota |
| Token | — | vedi §2. Vuoto in modifica = resta quello salvato |
| Progetti | tutti quelli visibili | le chiavi dei progetti da leggere, una per riga. Vuoto = tutti i progetti visibili al token (fino a 2000) |
| Ramo | il principale | il ramo da leggere in ogni progetto, per esempio `develop`. Cambiarlo cancella le letture salvate |
| Ogni quanti minuti | 60 | da 10 minuti a 24 ore |
| Rete e certificati | — | vedi §8 |

Poi, nel pannello dell'integrazione. In cima un elenco in cinque passi dice a che punto sei: token salvato, connessione provata, progetti letti, progetti associati, quality gate letti.
1. **Prova la connessione.** Regia controlla il token, legge l'elenco dei progetti e il quality gate di al massimo 10 progetti (quelli indicati per chiave, o i primi visibili). Il messaggio dice con chi ha parlato e quanti progetti vede il token: «Connessione riuscita con https://sonar.azienda.it. Progetti visibili al token: 42.». Sotto ci sono i progetti letti dalla prova e, su SonarQube Server, la versione.
2. **Progetti → Leggi i progetti da Sonar**, poi conferma le proposte (§4).
3. **Sincronizzazioni → Sincronizza adesso**, oppure si aspetta il job periodico.

## 4. Progetti e applicazioni

Un progetto Sonar corrisponde a un'applicazione del catalogo. Nella scheda **Progetti**, con **Leggi i progetti da Sonar**, Regia legge l'elenco e propone l'applicazione; una persona conferma:
1. **dalla chiave del progetto:** se la chiave, o la sua parte dopo `organizzazione_` (la chiave predefinita di SonarQube Cloud), dopo l'ultimo `:` (Maven) o dopo l'ultimo `/`, è il nome di un **servizio della pipeline** o di un **repository** GitHub, GitLab o Gitea già associato, propone la sua applicazione;
2. **dal nome del progetto**, come gli altri connettori.

Le proposte si confermano una per una o in blocco. Un progetto si può associare a mano a un'altra applicazione, o ignorare. Un progetto che il token non vede più resta, segnato «non più visibile»: l'associazione non si perde.

Più progetti possono andare sulla stessa applicazione (per esempio il backend e il frontend).

## 5. Quando legge

Ogni sincronizzazione, a intervallo o con **Sincronizza adesso**:
1. rilegge l'elenco dei progetti e aggiorna le proposte;
2. per ogni **progetto associato** legge rami, quality gate e metriche.

I progetti non associati non si leggono: confermare un'associazione anticipa la lettura successiva.

Un errore su un progetto (permesso mancante, ramo non analizzato) non ferma gli altri: la sincronizzazione finisce «con errori» e dice quale. Un token rifiutato, un problema di rete o il limite di richieste di SonarQube Cloud la fermano; dopo un limite di richieste riparte dopo l'attesa che Sonar chiede.

## 6. Cosa si vede

**Scheda dell'applicazione → Servizi e rilasci → Qualità del codice.** Per ogni progetto associato e letto:
- lo stato del quality gate;
- le condizioni non superate, con il valore e la soglia (per esempio `new_coverage 62,5 (minimo 80)`);
- le metriche e i rating;
- quando è stata fatta l'analisi e quando l'ha letta Regia;
- il link alla pagina del progetto in Sonar.

Il riquadro compare solo se c'è almeno un progetto letto, a chi può leggere le applicazioni.

## 7. Gate di rilascio e condizioni

### Regola «Qualità del codice»
In **Configurazione → Gate di rilascio** si aggiunge la regola **Qualità del codice** a un ambiente. Passa se il quality gate di Sonar è superato per **tutti** i progetti associati all'applicazione del rilascio. Non passa se un progetto:
- ha il quality gate non superato (il messaggio elenca le condizioni);
- non ha un quality gate calcolato (mai analizzato, o senza gate);
- ha l'ultima analisi più vecchia di **Analisi al massimo di giorni fa** (0 = l'età non conta).

Senza progetti Sonar associati la regola non si applica, a meno di **Senza progetti Sonar letti il gate non passa**.

La regola guarda l'**ultima lettura** del ramo configurato (di solito il principale), non la versione esatta che si rilascia: se serve la certezza sulla versione, il quality gate va controllato anche nella pipeline e mandato come controllo del rilascio ([API di push](devsecops-api.md)), da chiedere con la regola «Controlli della pipeline». Il gate superato è un'evidenza GRC se il controllo è mappato sulla sorgente «Decisione del gate superata».

### Fatti per le condizioni
Sull'applicazione:

| Fatto | Che cosa |
|---|---|
| `sonar_progetti` | progetti Sonar letti (0 se nessuno) |
| `sonar_gate_superato` | sì se il quality gate è superato da tutti |
| `sonar_gate_falliti` | progetti con il quality gate non superato |
| `sonar_bug`, `sonar_vulnerabilita`, `sonar_hotspot_da_rivedere`, `sonar_code_smell` | somme sui progetti |
| `sonar_copertura` | la copertura più bassa tra i progetti (%) |
| `sonar_duplicazioni` | la quota di righe duplicate più alta (%) |
| `sonar_rating_sicurezza` | il rating di sicurezza peggiore (A–E) |
| `sonar_analisi_giorni` | i giorni dall'analisi più vecchia |

Esempi: una regola del gate di tipo **Condizione libera** con `sonar_copertura: >=80`, oppure `sonar_gate_superato: sì sonar_analisi_giorni: <=7`. Senza progetti Sonar esiste solo `sonar_progetti: 0` e le condizioni sugli altri fatti non sono vere.

## 8. Rete, proxy e certificati

Come per gli altri connettori:
- **Rete interna:** un SonarQube nella rete aziendale vuole «Sonar è nella rete interna», che l'operatore deve consentire con `REGIA_CONNECTOR_ALLOW_PRIVATE`.
- **Proxy:** «Usa il proxy in uscita» passa dal proxy dell'operatore (`REGIA_CONNECTOR_PROXY`).
- **CA interna:** un certificato firmato dalla CA aziendale vuole la CA nel campo «CA interna».

Se davanti a Sonar c'è un accesso SSO che risponde con una pagina HTML, la prova di connessione lo dice: la Web API deve essere raggiungibile con il token, senza SSO.

## 9. Provarlo

**Senza Sonar:** `regia dev fake-sonar` (binario di sviluppo: `make build-dev`) avvia un finto SonarQube con dati inventati.
- Avvia Regia con `--dev`, che accetta `http://127.0.0.1`.
- Indirizzo `http://127.0.0.1:8192`, token `squ_finto_sviluppo`, organizzazione vuota.
- Progetti: `acme_catalogo-prodotti` (gate superato), `acme_ordini-web` (gate non superato sulla copertura del codice nuovo, con un ramo `release/2.4`), `acme_strumenti-interni` (mai analizzato).
- `--organization acme` simula SonarQube Cloud: l'organizzazione diventa obbligatoria. `--basic` simula SonarQube 9.x.
- `--regia-demo` usa le chiavi dei servizi del tenant demo (`pagamenti-gateway`, `clienti-api`…): le proposte arrivano dai servizi.

## 10. Verificare che funzioni

1. **Prova la connessione** finisce con «Connessione riuscita…» e nessun progetto «non leggibile». Un avviso «nessun quality gate calcolato» su un progetto è normale se non è mai stato analizzato.
2. In **Progetti** i progetti che ti servono sono «associato».
3. In **Sincronizzazioni** l'ultima è «riuscita». La riga dice quanti progetti ha letto su quanti associati e quanti gate non sono superati.
4. Nella scheda dell'applicazione, **Servizi e rilasci**, il riquadro **Qualità del codice** mostra il quality gate e la data dell'analisi. **Apri in Sonar** porta allo stesso progetto: lo stato deve coincidere.

Con le API (vedi [api.md](api.md)) lo stesso controllo si fa con un token API:
- `POST /api/v1/devsecops/sonar/integrations/{id}/sync` avvia una sincronizzazione (serve `tenant.admin`);
- `GET /api/v1/devsecops/sonar/integrations/{id}/runs` dà l'esito delle ultime;
- `GET /api/v1/devsecops/sonar/quality?application=<id>` dà le letture di un'applicazione (serve `element.read`).

La prova di connessione e le modifiche della configurazione vogliono una sessione: con un token API rispondono 403.

## 11. Errori tipici

| Messaggio | Che cosa fare |
|---|---|
| «Sonar non ha accettato il token (401)» oppure «Sonar non riconosce il token» | il token è sbagliato, scaduto o revocato. Crea un token utente nuovo (My Account → Security) e incollalo nell'integrazione |
| «Il token non vede nessun progetto» | l'utente tecnico non ha **Browse** sui progetti, oppure su SonarQube Cloud l'organizzazione è sbagliata. Dai il permesso in Sonar e riprova |
| «Sonar ha negato la lettura di «…» (403)» | al token manca **Browse** su quel progetto. Gli altri progetti si leggono lo stesso |
| «non trovato su Sonar (404)» | chiave del progetto, ramo o organizzazione sbagliati. Controlla il campo **Progetti** e il **Ramo**: il ramo deve essere stato analizzato |
| «su SonarQube Cloud serve la chiave dell'organizzazione» | l'indirizzo è `https://sonarcloud.io`: scrivi la chiave in **Organizzazione Sonar** |
| «destinazione non consentita dalla protezione SSRF: indirizzo interno» | Sonar è nella rete interna. L'operatore imposta `REGIA_CONNECTOR_ALLOW_PRIVATE=true` e tu spunti «Sonar è nella rete interna» |
| «certificato TLS non valido» | il certificato è firmato da una CA aziendale: incolla la CA in **CA interna (PEM)** |
| «nome host non risolto» oppure «Sonar non ha risposto in tempo» | controlla l'indirizzo; se la rete esce solo dal proxy, spunta **Usa il proxy in uscita** |
| «risposta di Sonar non leggibile … pagina HTML» | davanti a Sonar c'è un accesso SSO o un proxy. La Web API deve rispondere al token senza SSO |
| «Sonar chiede di rallentare» | limite di richieste di SonarQube Cloud: la sincronizzazione riparte da sola all'ora indicata |
| «serve https: il token viaggerebbe in chiaro» | usa l'indirizzo `https://`. `http://` si accetta solo con «Sonar è nella rete interna» o con Regia avviata in `--dev` |

## 12. Permessi, audit e limiti

- **Permessi:**
  - integrazioni, progetti, sincronizzazioni: `tenant.admin`, anche con un token API; le modifiche della configurazione solo con una sessione;
  - qualità del codice dell'applicazione: chi legge le applicazioni (`element.read`).
- **Audit.** Ogni creazione, modifica, cancellazione, prova, lettura dei progetti, associazione e sincronizzazione è nel registro di audit (`devsecops.sonar.*`), senza il token.
- **Limiti:**
  - al massimo 5 integrazioni Sonar per organizzazione;
  - 2000 progetti dall'elenco, 500 indicati per chiave;
  - un ramo per integrazione (per due rami servono due integrazioni);
  - nessuno storico delle analisi in Regia, solo l'ultima lettura;
  - le vulnerabilità di Sonar non diventano voci del registro delle vulnerabilità e non hanno SLA.
