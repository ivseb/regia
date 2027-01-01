# Esercizio: backup, ripristino, aggiornamenti e chiavi

Come si tiene in produzione un'istanza di Regia (piano, passo 17).
Le variabili, il file TOML facoltativo e i comandi di verifica sono nella [guida alla configurazione](configuration.md).

> **Avvertenza su `secrets.key`.**
> La chiave `<data>/keys/secrets.key` cifra i segreti MFA degli utenti, i segreti dei webhook, delle integrazioni e dei provider AI.
> - **Se la perdi**, quei segreti non si decifrano più. Gli utenti con MFA non entrano finché un amministratore non azzera il loro MFA, e i webhook vanno riconfigurati.
> - **Se esce insieme a un dump del database**, chi li ha entrambi legge tutti i segreti.
>
> Per questo il backup la contiene, e un backup **non cifrato** va trattato come la chiave stessa.
> Cifra i backup con una passphrase (vedi sotto), oppure tienili dove solo l'amministratore arriva.
> `regia doctor` controlla che la chiave ci sia e che decifri i segreti del database.

## Configurazione

Le variabili d'ambiente, il file TOML facoltativo, i valori predefiniti e le regole di validazione sono nella [guida alla configurazione](configuration.md): qui non si ripetono. `regia config check` controlla la configurazione senza aprire connessioni e `regia config print` mostra i valori effettivi e la loro origine. Le sole impostazioni che questa pagina commenta sono quelle che cambiano l'esercizio: pool del database, lavori periodici, backup e metriche.

Le sezioni di questa pagina:

- [Cosa c'è nella cartella dati](#cosa-cè-nella-cartella-dati)
- [PostgreSQL incluso o esterno](#postgresql-incluso-o-esterno) e [servizi gestiti](#postgresql-esterno-e-servizi-gestiti)
- [Metriche e soglie d'allarme](#metriche-e-soglie-dallarme)
- [Quando `/readyz` risponde 503](#quando-readyz-risponde-503)
- [Backup](#backup), [ripristino](#ripristino) e [ritorno alla versione precedente](#copia-di-riserva-ripristino-e-ritorno-indietro-in-breve)
- [Più istanze: che cosa è protetto](#più-istanze-che-cosa-è-protetto-e-che-cosa-no)

## Cosa c'è nella cartella dati

| percorso | contenuto | nel backup |
| --- | --- | --- |
| `pg/` | cluster del Postgres incluso | sì, come dump coerente (`pg_dump -Fc`) |
| `keys/secrets.key` | chiave applicativa (32 byte, 0600) | sì |
| `keys/oidc-state.key` | firma del cookie del login OIDC | sì |
| `files/` | allegati, indirizzati per sha256, mai cancellati | sì (tranne `files/tmp/`, i caricamenti in corso) |
| `run/` | socket di Postgres | no |
| `backups/` | backup, se `REGIA_BACKUP_DIR` non indica altro | no |

Con un Postgres esterno (`DATABASE_URL`) il database non sta in `pg/`, ma chiavi e allegati restano nella cartella dati: il backup li prende da lì.

## PostgreSQL incluso o esterno

**Come si sceglie.** Lo decide una sola variabile: con `DATABASE_URL` vuota Regia usa il PostgreSQL incluso (`Config.Embedded()` in `internal/platform/config/config.go`), con `DATABASE_URL` valorizzata usa quello esterno e non avvia nulla. Non c'è altra opzione.

| | Incluso | Esterno |
| --- | --- | --- |
| Chi lo avvia | `regia serve` (pacchetto `internal/platform/embeddedpg`), come processo figlio | l'amministratore del database |
| Dove sta | `<data>/pg/`; solo socket unix in `<data>/run/`, permessi 0700, nessuna porta TCP | rete, con TLS consigliato (`verify-full`) |
| Parametri | `max_connections=100`, `shared_buffers=128MB`, fuso UTC | quelli del gestore |
| Ruoli | `mytrack_owner` e `mytrack_app`, creati da Regia | due ruoli preparati prima (vedi la sezione seguente) |
| Backup | `pg_dump` dal socket, anche a servizio avviato | `pg_dump` di versione uguale o successiva al server |
| Quando sceglierlo | una macchina, poco da amministrare | più repliche, servizio gestito, ripristino point-in-time già in uso |

**Versioni.** Il minimo accettato è la 16 (`MinMajor` in `embeddedpg.go`, controllato anche da `regia doctor`); il pacchetto include la 18. La CI prova la 18 con il PostgreSQL incluso e con l'esterno, la 16 con l'esterno e con il catalogo dello schema (`.github/workflows/ci.yml`). `pgvector` è facoltativo: senza, la ricerca semantica resta spenta. Un cluster su disco creato da una versione principale diversa dai binari non parte: vedi «Postgres di un'altra versione principale» più sotto.

**Che cosa controlla l'avvio** (`start` in `cmd/regia/bootstrap.go`, nell'ordine):

1. con il PostgreSQL incluso: crea la cartella dati, verifica che i binari siano almeno della 16, avvia il server (o, se un altro processo lo ha già avviato sulla stessa cartella, si collega) e attende fino a 30 secondi che accetti connessioni;
2. apre il pool del ruolo di piattaforma (`DATABASE_URL`);
3. se ci sono migrazioni nuove su un database già in uso, fa il backup automatico; se non riesce, l'avvio si ferma;
4. applica le migrazioni sotto un blocco consultivo (`pg_advisory_lock`): più repliche che partono insieme le applicano una volta sola;
5. apre il pool applicativo (`REGIA_APP_DATABASE_URL` con il database esterno, il ruolo `mytrack_app` con quello incluso);
6. `db.CheckApplicationAccess` rifiuta un ruolo applicativo che sia superutente, abbia `BYPASSRLS`, veda tabelle con `tenant_id` senza sicurezza a livello di riga o abbia privilegi diretti sulle partizioni;
7. solo dopo, `serve` carica le chiavi, avvia i lavori e apre la porta HTTP.

Finché l'avvio non è completo la porta HTTP non è aperta: un orchestratore vede «connessione rifiutata», non un 503. `regia doctor` fa controlli simili senza avviare il servizio e senza applicare migrazioni (vedi «Controllo dell'istanza»).

## PostgreSQL esterno e servizi gestiti

Con `DATABASE_URL` e `REGIA_APP_DATABASE_URL` Regia usa due ruoli sullo stesso database PostgreSQL (almeno 16, consigliato 18). Non avvia il server incluso. Per esempio, con un servizio gestito e la CA fornita dal gestore, configura il servizio con questi URL. Le password provengono dal gestore dei segreti o da un file delle password PostgreSQL accessibile solo all'utente del servizio.

```sh
DATABASE_URL='postgresql://mytrack_owner@db.example.org:5432/regia?sslmode=verify-full&sslrootcert=/etc/regia/ca.pem'
REGIA_APP_DATABASE_URL='postgresql://mytrack_app@db.example.org:5432/regia?sslmode=verify-full&sslrootcert=/etc/regia/ca.pem'
```

Con [`verify-full`](https://www.postgresql.org/docs/18/libpq-ssl.html) il client verifica la catena del certificato e il nome DNS del server. Usa il nome riportato sul certificato. `sslrootcert` indica il file PEM nel sistema in cui gira Regia, disponibile anche ai comandi di backup e ripristino. `require` da solo non garantisce la verifica del nome.

### Preparazione a cura dell'amministratore del database

1. Crea un database dedicato UTF-8. Il ruolo di `DATABASE_URL` deve possedere il database e gli oggetti di Regia o avere i corrispondenti privilegi di proprietà. Servono `CONNECT`, `CREATE` sul database per installare le estensioni, `USAGE` e `CREATE` sullo schema `public`, e `USAGE` sui linguaggi SQL e PL/pgSQL. Mantieni `public` come schema corrente. Solo ruoli fidati possono crearvi oggetti.
2. Assegna al ruolo di piattaforma `BYPASSRLS`. La sola proprietà delle tabelle è insufficiente con [`FORCE ROW LEVEL SECURITY`](https://www.postgresql.org/docs/18/ddl-rowsecurity.html). La piattaforma opera su più organizzazioni anche dopo l'avvio, per esempio nei lavori periodici e nell'amministrazione. Se il gestore impedisce questo privilegio e non offre un'identità compatibile, l'installazione attuale non è supportata.
3. Crea in anticipo il ruolo `mytrack_app` con `LOGIN NOSUPERUSER NOBYPASSRLS`, senza appartenenza al ruolo di piattaforma. Per creare un’organizzazione la piattaforma passa temporaneamente a `mytrack_app`. Autorizza questo verso del cambio di ruolo con `GRANT mytrack_app TO mytrack_owner WITH INHERIT FALSE, SET TRUE`. Servono `CONNECT` e `TEMPORARY` sul database (i report usano tabelle temporanee), `USAGE` su `public` e i permessi specifici assegnati dalle migrazioni. Non concedere accesso generale a tutte le tabelle o alle partizioni. Il ruolo di piattaforma può fare a meno di `CREATEROLE` se `mytrack_app` esiste già.
4. Abilita nel catalogo del gestore [le estensioni](https://www.postgresql.org/docs/18/sql-createextension.html) `pg_trgm` (indici e somiglianza), `unaccent` (ricerca) e `pgcrypto` (funzioni per le impronte). Lascia che la migrazione iniziale le crei in `public`. Se le preinstalli, usa l'identità delle migrazioni perché la base esegue anche `COMMENT ON EXTENSION`. `vector` resta facoltativa.
5. Le migrazioni creano funzioni, anche `SECURITY DEFINER`, trigger, viste, indici, sequenze, partizioni e politiche RLS. Modificano i privilegi predefiniti e assegnano diritti al ruolo applicativo. Devono poter usare i blocchi consultivi di sessione (`pg_advisory_lock`, `pg_advisory_unlock`). Usa una connessione diretta o un pool con affinità di sessione per la piattaforma. Durante il funzionamento servono anche `pg_advisory_xact_lock`, `set_config`, `gen_random_uuid`, `unaccent`, `similarity` e `digest`. I permessi sulle funzioni di Regia, tra cui `app_tenant`, `conf_viewer_ok` e `account_memberships`, sono definiti dalle migrazioni.

Esegui `regia doctor` prima e dopo `regia migrate`. Il controllo interroga i cataloghi con entrambe le connessioni, verifica i privilegi, la disponibilità o la posizione delle estensioni e, dopo la migrazione, l'esecuzione delle funzioni principali. Le restrizioni aggiuntive imposte dal fornitore possono emergere solo alla creazione effettiva degli oggetti. Verifica gli URL anche nel pannello del gestore, perché due server diversi potrebbero avere un database con lo stesso nome.

`regia migrate` si può eseguire prima della distribuzione. L'avvio continua a controllare e applicare le migrazioni tramite `DATABASE_URL`, sotto blocco e con backup automatico. Il processo mantiene il pool di piattaforma anche dopo le migrazioni.

### Limiti dei pool

I valori valgono anche per PostgreSQL incluso. Le durate accettano multipli interi di 1 ms fino a 2.147.483.647 ms (per esempio `500ms`, `3s`, `1m`).

| Variabile | Predefinito | Significato |
| --- | --- | --- |
| `REGIA_DB_POOL_SIZE` | `0` | Connessioni applicative per replica. Zero mantiene il massimo scelto da pgx o dall'URL. |
| `REGIA_DB_OWNER_POOL_SIZE` | `4` | Connessioni di piattaforma per replica, almeno una. |
| `REGIA_DB_ACQUIRE_TIMEOUT` | `0s` | Attesa complessiva per ottenere una connessione, inclusa l'eventuale apertura. Zero lascia la scadenza del chiamante. |
| `REGIA_DB_CONNECT_TIMEOUT` | `0s` | Tempo di connessione. Zero conserva le impostazioni del driver o dell'URL. |
| `REGIA_DB_LOCK_TIMEOUT` | `0s` | Attesa per ciascun blocco. Zero conserva il valore del server o dell'URL. |
| `REGIA_DB_STATEMENT_TIMEOUT` | `15s` | Limite per istruzione. Il migratore lo sospende per il corpo delle migrazioni. Zero disattiva il limite. |
| `REGIA_DB_IDLE_TRANSACTION_TIMEOUT` | `30s` | Inattività in transazione. Zero disattiva il limite. |

Per due repliche con 10 connessioni applicative e 4 di piattaforma ciascuna, prevedi 28 connessioni oltre a quelle per manutenzione, backup, distribuzione e altri client. Se imposti il limite di attesa dei blocchi, tienilo inferiore al limite per istruzione.

### Saturazione e sonde

Per limitare l'attesa quando tutte le connessioni sono occupate e fissare un tempo massimo per le istruzioni bloccate, configura per esempio questi tre valori.

```sh
REGIA_DB_ACQUIRE_TIMEOUT=250ms
REGIA_DB_LOCK_TIMEOUT=2s
REGIA_DB_STATEMENT_TIMEOUT=2400ms
```

Il primo limite vale per ciascuna acquisizione dal pool. [PostgreSQL applica il secondo separatamente a ogni blocco](https://www.postgresql.org/docs/18/runtime-config-client.html#GUC-LOCK-TIMEOUT). Due cancellazioni sulla stessa riga possono attendere più blocchi in successione. Il terzo limite copre l'intera istruzione SQL, incluse tutte le attese. Sceglilo tenendo conto anche delle interrogazioni più lunghe.

Alla scadenza le richieste API che falliscono ricevono HTTP 503 in `application/problem+json`. Regia non ripete la scrittura. Prima di ritentare da un client verifica l'esito delle operazioni già effettuate.

Usa `/readyz` per decidere se inviare traffico alla replica. La sonda verifica entrambi i pool, risponde 503 quando non ottiene una connessione entro il limite e torna a 200 appena entrambi rispondono. Usa `/healthz` per verificare la vitalità del processo. Questa sonda non consulta il database, anche se la richiesta contiene un cookie di sessione.

### Lavori periodici

`REGIA_WORKERS` vale `on` per impostazione predefinita. Con più repliche abilita i lavori su una sola e imposta `REGIA_WORKERS=off` sulle altre. Il servizio HTTP continua a gestire le azioni esplicite, compresi gli inviti via SMTP e gli import avviati dagli utenti. Solo le repliche con i lavori abilitati riprendono gli import ALM interrotti all’avvio. Con SMTP configurato anche le repliche HTTP accodano le email delle notifiche. Se nessuna replica ne cura l'invio, restano in attesa.

Imposta un intervallo a `0` per disattivare il singolo lavoro. Gli altri valori sono durate, per esempio `30s` o `5m`. Per la posta il minimo positivo è `10s`. Per i connettori l'intervallo indica ogni quanto controllare se ci sono sincronizzazioni in scadenza. Le frequenze impostate per ciascuna integrazione restano valide.

L'[elenco degli intervalli e dei valori predefiniti](configuration.md#lavori-periodici) è generato dalla configurazione del server. Per esempio, con queste impostazioni la replica controlla ogni trenta secondi le consegne dei webhook e lascia a un'altra replica la sincronizzazione GitHub.

```sh
REGIA_WORKERS=on
REGIA_WEBHOOK_INTERVAL=30s
REGIA_GITHUB_INTERVAL=0
```

Le chiamate ai fornitori AI, ai connettori e alla posta avvengono a transazione chiusa. La prova della connessione a un fornitore AI restituisce HTTP 409 se la configurazione cambia durante il contatto. Ripeti la prova dopo aver ricaricato le impostazioni. Le code di posta e webhook mantengono le politiche di riconsegna proprie. Per evitare di applicare due volte lo stesso evento, il destinatario di un webhook deve riconoscere l’identificativo `X-Regia-Event-Id` già elaborato per quella sottoscrizione.

### File e backup con più repliche

Tutte le repliche devono leggere le stesse `keys/secrets.key` e `keys/oidc-state.key`. Prepara le chiavi una volta, prima dell'avvio concorrente, e distribuiscile con permessi 0600. Monta lo stesso spazio persistente per `files/`, compresa la cartella temporanea sullo stesso filesystem degli allegati. Al termine di un caricamento il file deve essere immediatamente leggibile da ogni replica. Le cartelle di esecuzione restano locali.

Pianifica un solo backup per l'intera installazione da una replica che accede alle chiavi, agli allegati condivisi e al database con `DATABASE_URL`. Usa il comando e la cifratura descritti di seguito. Il backup del solo database offerto dal gestore esclude chiavi e allegati. In caso di ripristino ferma le scritture su tutte le repliche, ripristina database e file dalla stessa copia e verifica le chiavi prima del riavvio.

## Backup

```bash
regia backup --data /var/lib/regia --out /var/backups/regia/manuale.tar
regia backup --data /var/lib/regia --dir /var/backups/regia --keep 14   # nome con data e ora
regia backup --data /var/lib/regia --encrypt                              # chiede la passphrase
regia backup --data /var/lib/regia --passphrase-file /etc/regia/backup-passphrase
```

- **Mentre il servizio è avviato:** funziona. `pg_dump` legge un'istantanea coerente senza bloccare le scritture, e il comando si aggancia al Postgres incluso già avviato.
- **Con il servizio fermo:** avvia Postgres per il tempo del dump e poi lo ferma. Non applica migrazioni: il backup fotografa il database com'è.
- **Allegati:** si copiano dopo il dump. Non si cancellano mai e nascono prima della riga che li cita, quindi ogni allegato nominato nel dump è nell'archivio.
- **Scrittura:** il file nasce con permessi 0600, in modo atomico (file temporaneo e rename). Un backup interrotto non lascia un file che sembra buono.
- **Utente:** il comando va eseguito con l'utente del servizio (`runuser -u regia -- …`), che è il proprietario della cartella dati.

### Formato

È un archivio tar, leggibile anche senza Regia:

```
manifest.json      versione e commit di Regia, versioni di Postgres e di pg_dump,
                   migrazioni applicate, estensioni (prima voce)
db/mytrack.dump    pg_dump in formato custom
keys/…             chiavi applicative
files/…            allegati
SHA256SUMS         checksum di tutte le voci (ultima voce)
```

`tar xf backup.tar && sha256sum -c SHA256SUMS` verifica l'archivio con gli strumenti standard.

### Cifratura

Con una passphrase l'archivio è cifrato con [age](https://age-encryption.org): scrypt per derivare la chiave, ChaCha20-Poly1305 a blocchi. L'estensione diventa `.tar.age`.

| come | dove |
| --- | --- |
| `--passphrase-file FILE` | per il singolo comando |
| `--encrypt` | chiede la passphrase a terminale, due volte |
| `REGIA_BACKUP_PASSPHRASE_FILE` | per i backup automatici e periodici (consigliato: file 0400 fuori dalla cartella dati) |
| `REGIA_BACKUP_PASSPHRASE` | alternativa in variabile d'ambiente |

- **Lunghezza:** la passphrase ha almeno 12 caratteri.
- **Senza Regia:** si apre anche con il comando `age -d backup.tar.age > backup.tar`.
- **Senza passphrase non si recupera nulla:** custodiscila separata dai backup (per esempio in un gestore di password aziendale).
- **Cambio di passphrase:** vale per i backup nuovi; quelli vecchi restano con la loro, quindi tieni traccia di quale vale per quali date.

### Backup automatico prima delle migrazioni

Quando `serve` (o `migrate`, `tenant`, `member`) trova migrazioni nuove da applicare a un database già in uso, prima fa un backup in `REGIA_BACKUP_DIR` con nome `auto-<data e ora>.tar[.age]`, poi applica le migrazioni.

- **Retention:** si tengono gli ultimi `REGIA_BACKUP_KEEP` backup automatici.
- **Primo avvio:** su un database vuoto non c'è niente da salvare, e il backup non si fa.
- **Se il backup non riesce,** l'avvio si ferma: aggiornare senza un punto di ritorno è peggio che non aggiornare.

| variabile | default | uso |
| --- | --- | --- |
| `REGIA_BACKUP_DIR` | `<data>/backups` | cartella dei backup automatici e di `regia backup` senza `--out`; meglio su un altro disco |
| `REGIA_BACKUP_BEFORE_MIGRATE` | `true` | `false` salta il backup prima delle migrazioni (per esempio con un Postgres gestito che ha già il ripristino point-in-time) |
| `REGIA_BACKUP_KEEP` | `5` | backup automatici da tenere; `0` = tutti |
| `REGIA_BACKUP_PASSPHRASE_FILE` | vuota | cifra i backup con la passphrase del file |
| `REGIA_BACKUP_PASSPHRASE` | vuota | come sopra, in chiaro nella variabile |

Con un Postgres esterno serve `pg_dump` della stessa versione principale del server, o successiva: nel PATH oppure in `REGIA_PG_BIN`.

### Backup periodico con systemd

In `deploy/systemd/` ci sono gli esempi: `regia.service`, `regia-backup.service` e `regia-backup.timer`. Il timer fa un backup ogni notte alle 2:30 e tiene gli ultimi 14.

```bash
install -d -o regia -g regia -m 0700 /var/backups/regia
cp deploy/systemd/regia-backup.service deploy/systemd/regia-backup.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now regia-backup.timer
systemctl list-timers regia-backup.timer       # prossima esecuzione
systemctl start regia-backup.service           # un backup adesso
journalctl -u regia-backup.service -n 20       # esito
```

- **Backup periodici e automatici:** i periodici si chiamano `regia-<data e ora>.tar`, gli automatici `auto-…`. Le due retention sono separate.
- **Copia fuori dalla macchina:** un backup sullo stesso disco non protegge da un guasto del disco. Copia la cartella altrove, per esempio con l'`ExecStartPost` commentato nella unit (rsync o rclone) o con il backup della macchina virtuale.
- **Controllo:** `regia doctor` avverte se l'ultimo backup ha più di 48 ore.

## Ripristino

```bash
regia restore --check --in backup.tar.age                       # verifica senza ripristinare
regia restore --in backup.tar.age --data /var/lib/regia-nuova  # cartella dati nuova
regia doctor --data /var/lib/regia-nuova
regia serve --data /var/lib/regia-nuova
```

1. **Verifica dell'archivio.** `--check` legge tutto l'archivio, verifica i checksum e la compatibilità, e mostra il manifest.
2. **Compatibilità.** Si controlla prima di scrivere qualcosa:
   - il formato dell'archivio deve essere noto;
   - il backup non deve contenere migrazioni che questo binario non conosce, cioè non deve venire da una versione più recente;
   - `pg_restore` deve essere almeno della versione di `pg_dump` che ha creato il dump.

   Un backup **più vecchio** del binario va bene: al primo `serve` le migrazioni mancanti si applicano, con il loro backup automatico.
3. **Destinazione.**
   - Con il Postgres incluso: cartella dati nuova; `initdb` lo fa il ripristino.
   - Con `DATABASE_URL`: il database deve essere vuoto. Il ruolo `mytrack_app` si crea se manca, oppure lo crea prima l'amministratore del database.
4. **Database.** Si ripristina con `pg_restore --single-transaction`: o tutto o niente. Seguono `ANALYZE` (le statistiche non sono nel dump), poi chiavi e allegati, verificati con i checksum.
5. **pgvector.** Se il backup ha pgvector e la destinazione no (per esempio l'immagine `PGVECTOR=false`), il ripristino prosegue senza la tabella `embeddings`. Sono dati derivati della ricerca semantica, che senza pgvector resta spenta.

### Ripristino sopra l'istanza esistente

Per tornare a un backup sulla stessa macchina:

```bash
systemctl stop regia
runuser -u regia -- env REGIA_PG_BIN=/usr/lib/postgresql/18/bin \
  /opt/regia/bin/regia restore --in /var/backups/regia/auto-20261124T183000Z.tar --data /var/lib/regia --force
systemctl start regia
```

- **Cosa fa `--force`:** non cancella nulla. Sposta `pg/`, `keys/` e `files/` esistenti in `<data>/pre-restore-<data e ora>/`; quando tutto funziona si eliminano a mano.
- **Servizio avviato:** il ripristino si rifiuta se Postgres incluso è ancora in esecuzione sulla cartella.
- **Se il ripristino fallisce,** il cluster appena creato si toglie. Per tornare allo stato di prima, rimetti a posto le cartelle spostate.

## Organizzazioni e superamministratore

Le organizzazioni (tenant) si creano dall'interfaccia (voce «Gestisci organizzazioni», pagina `/platform/organizations`), ma solo dal **superamministratore dell'istanza**. Quel ruolo non si dà dall'interfaccia: lo si assegna da riga di comando a un account già esistente.

```
regia platform-admin grant  --data ./data --email nome@dominio   # dà il ruolo
regia platform-admin revoke --data ./data --email nome@dominio   # lo toglie
regia tenant create --data ./data --slug acme --name "ACME S.p.A." --admin-email nome@dominio --platform-admin
```

`tenant create` resta il modo per creare la prima organizzazione (e il primo account); `--platform-admin` rende superamministratore anche quell'account. Dettagli in [development/organizations.md](development/organizations.md).

Dalla stessa pagina il superamministratore **sospende** un'organizzazione (nessuno entra, i dati restano) e, una volta sospesa, la **elimina** per sempre riscrivendone l'identificativo. Fai prima un backup se potrebbe servire ancora: da Regia non si torna indietro, e il ripristino riguarda l'intera istanza, non una sola organizzazione. Restano gli account delle persone, i file in `files/` e una riga con nome, data e chi l'ha eliminata.

## Applicare un modello a un'organizzazione esistente

Un modello di partenza si può applicare anche a un'organizzazione che lavora già, da riga di comando, senza password, come `tenant provision`:

```
regia tenant apply-model --data ./data --slug acme --model lean_demand
```

- `--model` è la chiave del modello: `lean_demand` («Demand snello, valutazioni nel progetto»), `demand_project` («Dal demand al progetto», vedi la guida dei progetti) o `bank_insurance`. Il modello «persona sola» ha i suoi passi e si applica solo da «Inizia da qui».
- Non cancella niente. Crea ciò che manca (per `lean_demand` i quattro tipi di valutazione sul progetto e sui work package) e pubblica **nuove versioni** dei processi coinvolti: processo delle richieste, del progetto e del work package. I tipi di valutazione sulla richiesta restano.
- Le richieste e i work package già avviati restano sulla versione con cui sono partiti. Le nuove partono dalla versione nuova.
- Un processo con una bozza aperta non si tocca: il comando lo elenca fra quelli «lasciati com'erano». Pubblica o scarta la bozza e rilancia.
- Rilanciare non crea doppioni né nuove versioni.
- Nel registro di audit l'applicazione risulta fatta dal **sistema** (`setup.model.apply`, con `cli: true`), come le nuove versioni dei processi.

**Tornare indietro.** Le versioni precedenti restano nella storia del processo. In «Inizia da qui» → Che cosa ha portato i tre processi risultano «modificati»: **Ripristina** li riporta alla versione di partenza, come nuova versione, dopo aver mostrato cosa cambia. I tipi di valutazione sul progetto si archiviano da Configurazione → Valutazioni. Dettagli in [Valutazioni](assessments.md) e in [development/project-assessments.md](development/project-assessments.md).

## Aggiornamento

Per i pacchetti firmati seguire [Installazione, ritorno e più istanze](upgrades.md). La procedura seguente riguarda la sostituzione manuale del binario.

1. **Controllo con il binario nuovo**, a servizio ancora avviato:

   ```bash
   runuser -u regia -- /opt/regia/bin/regia.new doctor --data /var/lib/regia
   ```

   Mostra quante migrazioni si applicheranno. Si ferma con un errore se qualcosa non va: disco quasi pieno, chiave mancante o diversa, `pg_dump` assente, cluster di un'altra versione di Postgres.
2. **Sostituzione.** Il binario attuale si tiene come `regia.prev`, poi si mette il nuovo al suo posto e si riavvia il servizio.
3. **Avvio.** Se ci sono migrazioni nuove, `serve` fa il backup automatico (`auto-…`) e poi le applica. Nei log compaiono «backup automatico scritto» e «migrazioni applicate».
4. **Verifica.** `/healthz` risponde, poi `regia doctor` non segnala errori.

**Tornare indietro.**
- **Di un rilascio:** basta `regia.prev`, perché le migrazioni sono additive e retrocompatibili per un rilascio (`architecture.md` §10). `doctor` del binario vecchio lo segnala come avvertenza («migrazioni che questo binario non conosce»).
- **Di più rilasci, o dopo un problema nei dati:** ripristina il backup `auto-…` fatto prima dell'aggiornamento con `restore --force`, poi usa il binario di allora.

**Migrazioni lunghe.**
- Gli indici su tabelle grandi (`elements`, `activities`, `element_values`) si creano senza bloccare le scritture, con `create index concurrently` nelle migrazioni marcate `-- regia:no-transaction`. Il servizio resta usabile mentre l'indice si costruisce. Dettagli in `docs/development/fiscal-year.md`, sezione «Migrazioni».
- Le migrazioni non hanno limite di tempo, mentre le richieste hanno 15 secondi: un aggiornamento con molti dati può tenere l'avvio fermo più a lungo del solito, e il controllo di salute va atteso di conseguenza.

**Postgres di un'altra versione principale** (per esempio dalla 17 alla 18). Il cluster su disco non parte con binari di un'altra versione, e `doctor` lo segnala. Due strade:
- `regia backup` con i binari vecchi, poi `regia restore` in una cartella nuova con quelli nuovi;
- `pg_upgrade`.

## Copia di riserva, ripristino e ritorno indietro: in breve

Le procedure complete sono nelle sezioni [Backup](#backup), [Ripristino](#ripristino) e [Aggiornamento](#aggiornamento) di questa pagina e in [Installazione, ritorno e più istanze](upgrades.md). Questa tabella dice quale scegliere.

| Situazione | Che cosa fai | Comando |
| --- | --- | --- |
| Vuoi un punto di ritorno prima di un intervento | backup manuale (a servizio avviato va bene) | `regia backup --data <dati>` |
| Un aggiornamento ha cambiato solo il binario, senza migrazioni nuove | rimetti il binario precedente (`regia.prev`, o `regia-installa rollback` per i pacchetti firmati) | — |
| L'aggiornamento ha applicato migrazioni e il binario vecchio le rifiuta o i dati sono sbagliati | ripristina il backup `auto-…` fatto prima della migrazione, poi avvia il binario precedente | `regia restore --check --in <file>`, poi `regia restore --in <file> --data <cartella nuova>` |
| Devi tornare indietro sulla stessa cartella dati | ripristino sopra l'istanza esistente: le cartelle attuali vengono spostate, non cancellate | `regia restore --in <file> --data <dati> --force`, a servizio fermo |
| Database esterno | database vuoto di destinazione, ruolo `mytrack_app` presente, `pg_restore` non più vecchio del `pg_dump` del backup | come sopra con `DATABASE_URL` e `REGIA_APP_DATABASE_URL` puntati alla destinazione |

- **Cosa si perde.** Le scritture fatte dopo il backup restano solo nel database aggiornato: conservalo finché non hai deciso come recuperarle.
- **Cosa non è nel backup del gestore del database.** Chiavi (`keys/`) e allegati (`files/`): per questo il backup di Regia le contiene.
- **Con `REGIA_BACKUP_BEFORE_MIGRATE=false`** non c'è il backup automatico: il punto di ritorno diventa il backup del gestore del database (per esempio il ripristino point-in-time), insieme a chiavi e allegati.
- **Prova il ripristino.** Un backup mai ripristinato non è verificato: almeno dopo ogni cambio di versione principale e una volta l'anno ripristina l'ultimo in una cartella nuova e lancia `regia doctor --data <cartella nuova>` (frequenza suggerita).

## Controllo dell'istanza: `regia doctor`

```
$ regia doctor --data /var/lib/regia
[ok]        cartella     /var/lib/regia, permessi 0700
[ok]        disco        41.2 GiB liberi su 60.0 GiB (69%) in /var/lib/regia
[ok]        postgres     binari di Postgres 18
[ok]        postgres     cluster su disco di Postgres 18
[ok]        postgres     server Postgres 18.7
[ok]        orologio     allineato con il database (differenza 0s)
[ok]        migrazioni   23 applicate, nessuna in attesa (ultima 0023_report)
[ok]        chiavi       secrets.key presente (0600)
[ok]        chiavi       secrets.key decifra i segreti MFA del database
[ok]        backup       pg_dump 18.7
[ok]        backup       pg_restore 18.7
[ok]        backup       ultimo backup regia-20261124T023112Z.tar (16h5m0s fa)
```

| area | cosa controlla |
| --- | --- |
| cartella | esistenza, proprietario uguale all'utente che esegue, permessi (0700 consigliati), scrittura |
| disco | spazio libero della cartella dati e di quella dei backup: avvertenza sotto 5 GiB o il 10%, errore sotto 1 GiB o il 2% |
| postgres | versione dei binari (almeno 16, consigliata 18), versione del cluster su disco uguale a quella dei binari, versione del server |
| orologio | differenza con l'orologio del database; con systemd, sincronizzazione NTP (i codici MFA valgono 30 secondi) |
| migrazioni | applicate, in attesa, modificate (errore: l'avvio si bloccherebbe), sconosciute (avvertenza: database di una versione più recente) |
| chiavi | `secrets.key` presente, di 32 byte, 0600. Se manca e nel database ci sono segreti cifrati è un errore. Verifica anche che decifri un segreto MFA |
| backup | `pg_dump` e `pg_restore` presenti e non più vecchi del server, età dell'ultimo backup |

- **Codice di uscita:** diverso da zero se un controllo fallisce. Si può usare negli script di deploy, prima di sostituire il binario in uso.
- **Con il Postgres incluso fermo:** lo avvia per il tempo dei controlli, senza `initdb` e senza migrazioni.

### Privilegi del ruolo applicativo

Con PostgreSQL incluso ed esterno, dopo le migrazioni e prima di servire richieste, Regia apre una connessione con il ruolo dell'applicazione. Anche `regia doctor` controlla quel ruolo. Il controllo fallisce se la connessione non riesce o se il ruolo soddisfa almeno una di queste condizioni.

- È superutente o ha `BYPASSRLS`.
- Accede in `public` a una tabella con `tenant_id` su cui la sicurezza a livello di riga non è attiva per il ruolo. Conta anche l'esenzione del proprietario.
- Ha privilegi diretti su una partizione figlia di `public`, anche su una sola colonna. Contano anche i privilegi ereditati e quelli di `PUBLIC`.

Per esempio, se la connessione applicativa usa il proprietario superutente, il controllo segnala l'errore seguente.

```text
[ERRORE]    postgres     Il ruolo applicativo non può essere superutente o avere BYPASSRLS.
```

Correggi il ruolo o i privilegi prima di avviare il server. Concedi l'accesso tramite la radice protetta dalla RLS e verifica le politiche sulle tabelle nuove. Il controllo non modifica i privilegi. Per i database precedenti alla revoca sulle partizioni, `doctor` può segnalare l'errore fino all'applicazione delle migrazioni.

## Rotazione delle chiavi

- **`oidc-state.key`** firma solo il cookie che dura il tempo di un login OIDC. Per cambiarla:
  1. ferma il servizio;
  2. cancella il file;
  3. riavvia: se ne crea una nuova.

  Si perdono soltanto i login OIDC in corso in quel momento.
- **`secrets.key`**: la rotazione automatica non c'è ancora (decisione da prendere: un comando `regia keys rotate` che ricifra MFA, webhook, integrazioni e provider AI in un'unica transazione). Oggi:
  - **per sostituirla in modo ordinato:** azzera l'MFA delle persone, che lo riattivano al primo accesso, e reimposta i segreti dei webhook e delle integrazioni. Fallo a servizio fermo, con una chiave nuova di 32 byte casuali (`head -c 32 /dev/urandom > secrets.key`, permessi 0600);
  - **se è stata esposta insieme a un dump:** stessa procedura, considerando compromessi tutti i segreti MFA e dei webhook. Avvisa i destinatari dei webhook di cambiare il segreto di verifica;
  - **dopo la rotazione:** fai subito un backup nuovo. Quelli vecchi contengono la chiave vecchia e vanno conservati o distrutti di conseguenza.
- **Passphrase dei backup:** vale per i backup nuovi (vedi «Cifratura»).
- **Credenziali del database:**
  - con il Postgres incluso non ce ne sono: si accede solo dal socket unix con permessi 0700;
  - con `DATABASE_URL` si cambiano sul server e nelle due variabili d'ambiente, poi si riavvia.

## Metriche e soglie d'allarme

Con `REGIA_METRICS_ADDR=127.0.0.1:9150` il processo espone `/metrics` in un listener separato, solo su `127.0.0.1`; senza, non apre alcuna porta (dettagli in [observability.md](observability.md)). Le serie esistenti sono queste (`internal/platform/telemetry`):

| Serie | Etichette | Che cosa dice |
| --- | --- | --- |
| `regia_http_requests_total` | `method`, `route`, `status_class` (`2xx`, `4xx`, `5xx`…) | richieste concluse |
| `regia_http_request_duration_seconds` | come sopra | istogramma delle durate |
| `regia_pool_in_use`, `regia_pool_idle` | `pool` (`app`, `owner`) | connessioni occupate e libere |
| `regia_pool_waiting` | `pool` | acquisizioni in attesa di una connessione |
| `regia_pool_wait_seconds_total` | `pool` | tempo cumulato di attesa con il pool vuoto |
| `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total` | `worker` | giri, giri falliti, elementi trattati di ogni lavoro periodico |
| `regia_job_duration_seconds` | `worker` | istogramma della durata di un giro |
| `regia_queue_pending` | `queue` (`email`, `webhook`) | eventi ancora da consegnare (dato del database, uguale su ogni replica) |
| `regia_queue_scrape_success` | — | 0 se il database non ha risposto entro un secondo: le misure `regia_queue_pending` mancano |
| `regia_queue_in_flight`, `regia_queue_attempts_total`, `regia_queue_errors_total` | `queue` | consegne in corso, tentativi ed errori di questo processo |
| `go_goroutines`, `go_memstats_alloc_bytes`, `go_gc_duration_seconds` | — | processo Go |

Le soglie che seguono sono **suggerite**: partono da valori prudenti e vanno tarate sul carico reale dell'istanza dopo qualche settimana di misure.

| Che cosa | Espressione (esempio) | Soglia suggerita | Gravità |
| --- | --- | --- | --- |
| Istanza non pronta | sonda su `/readyz` | 503 per più di 1 minuto | allarme |
| Errori del server | `sum(rate(regia_http_requests_total{status_class="5xx"}[5m])) / sum(rate(regia_http_requests_total[5m]))` | sopra l'1% per 10 minuti | allarme |
| Lentezza | `histogram_quantile(0.95, sum by (le) (rate(regia_http_request_duration_seconds_bucket[5m])))` | sopra 2 s per 10 minuti | avviso |
| Pool applicativo saturo | `regia_pool_in_use{pool="app"} / (regia_pool_in_use{pool="app"} + regia_pool_idle{pool="app"})` | sopra 0,9 per 5 minuti | avviso |
| Richieste in coda per una connessione | `regia_pool_waiting{pool="app"}` | maggiore di 0 per 2 minuti | avviso |
| Attesa sul pool | `rate(regia_pool_wait_seconds_total{pool="app"}[5m])` | sopra 0,1 per 10 minuti | avviso |
| Lavoro periodico in errore | `increase(regia_job_errors_total[1h])` per `worker` | maggiore di 3 in un'ora | avviso |
| Lavoro periodico fermo | `increase(regia_job_runs_total{worker="<nome>"}[1h])` sulla replica che ha i lavori | uguale a 0 (con un intervallo inferiore all'ora) | allarme |
| Giro troppo lungo | quantile 0,95 di `regia_job_duration_seconds` per `worker` | sopra metà dell'intervallo del lavoro | avviso |
| Posta o webhook accumulati | `regia_queue_pending` per `queue` | sopra 100 per 15 minuti | avviso |
| Consegne che falliscono | `rate(regia_queue_errors_total[15m]) / rate(regia_queue_attempts_total[15m])` | sopra 0,5 per 30 minuti | avviso |
| Misura delle code mancante | `regia_queue_scrape_success` | uguale a 0 per 5 minuti | avviso |
| Memoria | `go_memstats_alloc_bytes` | sopra l'80% del limite del contenitore | avviso |

Il numero di `regia_job_runs_total` cresce anche per i giri senza lavoro: un lavoro in salute ha giri e nessun errore. Sulle repliche con `REGIA_WORKERS=off` le serie dei lavori non crescono: scrivi le regole sulla replica che li esegue. Altri avvisi utili stanno fuori da Regia: spazio libero della cartella dati e dei backup (`regia doctor` avverte sotto 5 GiB o il 10%) e età dell'ultimo backup (oltre 48 ore).

## Quando `/readyz` risponde 503

`GET /readyz` (`Server.ready` in `internal/api/server.go`) non guarda altro che il database: esegue `DB.Ping` (`internal/platform/db/db.go`), che prova prima il pool applicativo, poi quello di piattaforma. Al primo errore risponde `503` in `application/problem+json` con codice `db.unavailable` e testo «database non raggiungibile»; altrimenti `200` con `ready`. La sonda ignora cookie e token. Nel log le richieste alle sonde stanno a livello `debug`: con il livello normale non si vedono.

Le cause possibili, **nell'ordine in cui il codice le controlla**:

1. **Il pool applicativo non ottiene o non riesce a usare una connessione.**
   - *Database fermo o irraggiungibile* (rete, DNS, firewall). Prova con `psql` o `regia doctor` dalla stessa macchina. Con il PostgreSQL incluso, cerca nei log del servizio le righe inoltrate da Postgres e controlla che il disco non sia pieno.
   - *Certificato o TLS non valido*, `sslrootcert` illeggibile dopo un cambio di CA. Il corpo del 503 non riporta l'errore del driver: ripeti la connessione a mano con gli stessi URL (`psql`) per leggerlo.
   - *Credenziali, `pg_hba.conf` o ruolo cambiati* (password ruotata, ruolo `mytrack_app` rimosso o con `NOLOGIN`): correggi sul server e riavvia con le variabili nuove.
   - *Connessioni esaurite sul server* (`max_connections`): somma i pool di tutte le repliche (`REGIA_DB_POOL_SIZE` e `REGIA_DB_OWNER_POOL_SIZE`) più gli altri client e confronta con il limite del server.
   - *Pool saturo*: tutte le connessioni sono occupate e `REGIA_DB_ACQUIRE_TIMEOUT` scade prima di averne una. Lo vedi da `regia_pool_waiting` e `regia_pool_in_use`. Cerca nella stessa finestra richieste lente o transazioni lunghe (`pg_stat_activity`); se è un picco legittimo, alza il pool o la replica.
2. **Il pool di piattaforma non risponde**, mentre quello applicativo sì. Succede quando le due URL puntano a utenti o server diversi, o quando il ruolo di piattaforma ha il limite di connessioni (`ALTER ROLE … CONNECTION LIMIT`) già raggiunto. Controlla `DATABASE_URL` e il limite del ruolo. Il pool di piattaforma ha 4 connessioni per replica (`REGIA_DB_OWNER_POOL_SIZE`): lavori lunghi o migrazioni possono occuparle.

Che cosa `/readyz` **non** controlla: migrazioni, chiavi (`secrets.key`), spazio su disco, SMTP, i lavori periodici, i connettori. Per questi usa `regia doctor`, i log e le metriche. Un 503 che dura un istante durante un riavvio del database è normale; l'orchestratore deve togliere la replica dal traffico e rimetterla appena torna a 200. `/healthz` risponde `ok` senza consultare il database: serve solo a sapere che il processo vive, e un 503 su `/readyz` non è un motivo per riavviare il processo.

## Più istanze: che cosa è protetto e che cosa no

Più repliche sullo stesso database sono supportate con queste regole, ricavate dal codice (le prove riproducibili sono in [upgrades.md](upgrades.md#prove-riproducibili)). I lavori periodici sono pensati per una replica sola: la protezione per righe e per blocchi evita i doppioni in molti casi, non in tutti.

### Che cosa è protetto

| Che cosa | Come | Dove |
| --- | --- | --- |
| Migrazioni | blocco consultivo di sessione `pg_advisory_lock` | `internal/platform/db/migrate.go` |
| Catena del registro di audit | `pg_advisory_xact_lock` per organizzazione | `internal/platform/audit/internal/auditsql/chain.sql.go` |
| Scritture concorrenti su più aree (campagne di accesso, brief di progetto, tranche dei fornitori, requisiti, valutazioni, modelli di change, DevSecOps, deleghe) | `pg_advisory_xact_lock` con chiave dell'oggetto | query e moduli con `advisory_xact_lock` |
| Giro di revisione degli accessi, avvisi di budget, scadenze dei rischi | `pg_try_advisory_xact_lock` per lavoro e organizzazione: chi non lo ottiene salta il giro | `db.TryTenantJob` in `internal/platform/db/jobs.go` |
| Consegna della posta e dei webhook | righe prese con `for update skip locked`: ogni evento va a una replica sola | `internal/engine/notify`, `internal/engine/webhooks` |
| Scadenze e promemoria su righe (accessi, deroghe ai requisiti, fine emergenza, vulnerabilità ed eccezioni, promemoria della knowledge e dei report, riorganizzazioni, notifiche degli incidenti, versioni dei processi, scadenze delle approvazioni) | `for update … skip locked` sulle righe da trattare | query dei moduli corrispondenti |
| Sincronizzazione dei connettori (GitHub, GitLab, Gitea, ServiceNow, ALM, SonarQube) | riga di «lease» per integrazione (`lease_until`) | `internal/modules/devsecops/connectors/*/sync.go` |
| Sessioni e revoca | le sessioni stanno nel database: una revoca vale su tutte le repliche | `internal/platform/auth` |

### Che cosa è locale a ogni processo

| Che cosa | Effetto con più repliche | Dove |
| --- | --- | --- |
| Eventi in tempo reale (SSE) | un browser riceve solo gli eventi delle modifiche passate dal processo a cui è collegato | `internal/api/shared/events.go` (`hub`) |
| Cache del cruscotto e della roadmap | l'invalidazione è locale: un'altra replica può servire dati vecchi fino a 60 secondi (`swrTTL`) | `internal/api/shared/swr.go` |
| Cache dei moduli attivi per organizzazione | si azzera subito sul processo che scrive, sugli altri dopo al più 10 secondi (`moduleCacheTTL`) | `internal/api/shared/modules.go` |
| Limite dei tentativi di accesso e degli endpoint OAuth | contatori in memoria: il limite vale per replica | `internal/platform/auth/limiter.go`, `internal/api/shared/challenge.go` |
| Stato del login OIDC | cookie firmato: serve la stessa `keys/oidc-state.key` e la stessa configurazione OIDC su tutte le repliche | `cmd/regia/serve.go` |
| Allegati e chiavi | stanno nella cartella dati: devono essere lo stesso volume condiviso | vedi «File e backup con più repliche» |
| Importazioni ALM manuali | più transazioni; all'avvio una replica può riprendere un'importazione ancora in corso altrove | vedi [upgrades.md](upgrades.md#due-processi-sullo-stesso-database) |
| Cache di dati immutabili (versioni dei processi, cataloghi dei requisiti, modelli dei questionari) | chiavi con l'identificativo della versione pubblicata: non diventano vecchie | `internal/engine/core/workflow.go`, `internal/modules/requirements/catalog.go`, `internal/modules/reviews/reviews.go` |

### Che cosa non è protetto, o non è verificato

- **Lavori periodici senza protezione propria.** Per questi il codice non mostra un blocco né una riga riservata: se due repliche li eseguono insieme possono duplicare un avviso o un calcolo. Per questo la regola resta **una sola replica con `REGIA_WORKERS=on`**. Sono: automazioni dei processi, calcolo degli indicatori, ricalcolo della conformità, metriche DORA, fotografia giornaliera dell'earned value, cadenza dei test di sicurezza, SLA delle valutazioni, promemoria delle condizioni dei test, solleciti della campagna Demand, promemoria delle prenotazioni degli organi, conservazione delle conversazioni AI e aggiornamento delle wiki personali. Per ciascuno l'esito con due repliche è **da verificare** nel modulo.
- **Pulizia delle sessioni scadute.** Cancella righe già scadute: un doppio giro è innocuo, ma non è stato verificato. **Da verificare.**
- **Codice di primo avvio** (`keys/setup.code`, `InitialSetup` in `internal/api/shared/initial_setup.go`). Ogni avvio invalida il codice precedente: avviando più repliche insieme su un'istanza vuota solo l'ultimo codice scritto vale. Avvia una replica sola finché l'istanza è vuota. **Da verificare** con repliche concorrenti.
- **Fuso orario e calendari aziendali in memoria** (`tzCache` in `internal/engine/search/query_plan.go`, calendari in `internal/platform/calendar`). Se si cambia il fuso o il calendario di un'organizzazione, le altre repliche possono usare il valore vecchio. **Da verificare** per quanto a lungo.
- **Posta in uscita.** Con SMTP configurato tutte le repliche accodano le email, ma invia solo chi ha i lavori attivi: se nessuna replica li ha, le email restano in attesa (vedi «Lavori periodici»).
- **Arresto dopo una consegna esterna.** Un arresto fra la consegna di una notifica e la conferma nel database può farla rinviare: i destinatari dei webhook devono riconoscere `X-Regia-Event-Id`.
- **Pool.** Il conto delle connessioni è per replica (vedi «Limiti dei pool»): con più repliche somma i pool e controlla `max_connections`.

Per la messa in opera più semplice: una replica con i lavori (`REGIA_WORKERS=on`) e le altre solo HTTP (`off`), tutte con lo stesso volume dei dati e dietro un bilanciatore con affinità di sessione, se i browser devono vedere subito le modifiche degli altri.

## Docker

```bash
docker build -f deploy/Dockerfile -t regia .                              # con pgvector
docker build -f deploy/Dockerfile --build-arg PGVECTOR=false -t regia .   # senza
docker run -d --name regia -p 8080:8080 -v regia-data:/data --stop-timeout 60 regia
docker exec regia regia doctor
docker exec regia regia backup                       # in /data/backups
docker cp regia:/data/backups ./backups-regia        # copia fuori dal volume
```

- **Base:** Alpine 3.24. Di Postgres 18 ci sono solo `postgres`, `initdb`, `pg_dump`, `pg_restore`, i moduli e i file di share, più le librerie a cui sono collegati (verificate con `ldd`). `pg_ctl` e `psql` non servono e non ci sono.
- **Utente:** `regia`, uid 10001, non root. Volume `/data` con permessi 0700.
- **Controllo di salute:** la sonda Go richiede `http://127.0.0.1:8080/healthz` senza proxy o reindirizzamenti e accetta solo HTTP 200, con 120 secondi di avvio per `initdb`, migrazioni e backup automatico.
- **Processo 1:** `tini`. Inoltra SIGTERM a regia, che chiude le richieste (fino a 20 s) e poi ferma Postgres (fino a 20 s). Il default di Docker è 10 secondi: usa `--stop-timeout 60` o `stop_grace_period: 60s` in compose. Un arresto troppo breve fa ripartire Postgres in modalità di recupero.
- **Ripristino in un volume nuovo:**

  ```bash
  docker run --rm -v ./backups-regia:/backups:ro -v regia-nuovo:/data regia restore --in /backups/<file>
  ```

### Verifica dell’immagine

Per aggiornare i pacchetti di sistema anche se il tag Alpine non è cambiato, ricostruisci gli stadi che installano Postgres e le librerie di esecuzione. La CI e il rilascio usano lo stesso criterio. Controlla ogni architettura che distribuisci e includi anche gli avvisi privi di correzione.

```bash
docker buildx build --pull --no-cache-filter pg,runtime --load -f deploy/Dockerfile -t regia:verifica .
grype docker:regia:verifica --by-cve
```

L’immagine di produzione comprende i pacchetti Alpine installati in una radice separata e il loro inventario apk. Per avviare Postgres contiene la shell Dash. Il comando `cat` usato al primo accesso è fornito da uutils.

Postgres, Dash e pgvector sono copiati dagli stadi di compilazione. Verificane le versioni anche nel registro di build, perché uno scanner basato sui pacchetti può non riconoscere questi file. Il Dockerfile compila pgvector per Postgres 18 e controlla l’impronta dell’archivio prima di estrarlo. Quando aggiorni `PGVECTOR_VERSION`, verifica e aggiorna anche `PGVECTOR_SHA256`. Per controllare la versione disponibile nell’immagine usa `docker run --rm --entrypoint cat regia:verifica /usr/share/postgresql18/extension/vector.control`.

### Immagine demo

La demo usa lo stesso insieme di pacchetti della produzione. Durante la build uno stadio isolato senza accesso alla rete esterna prepara i dati con gli script di sviluppo e crea un backup logico per entrambe le architetture. Le date relative degli esempi si riferiscono alla build. Nell’immagine finale entrano il backup e il binario con il tag `devtools`. Bash, curl, Python e gli script restano nello stadio di preparazione.

Al primo avvio su un volume nuovo, `regia dev demo` ripristina il backup, elimina le sessioni e i token API di preparazione e ricifra le credenziali fittizie con una chiave nuova per il volume. L’archivio e la chiave degli esempi sono pubblici. Per cambiare la password iniziale imposta `REGIA_DEV_PASSWORD_FILE` al primo avvio. Usa esclusivamente dati di prova e pubblica la porta solo su `127.0.0.1`.

La demo richiede il Postgres incluso. Il file `.demo-pronta` permette di riusare i volumi delle demo precedenti. Senza questo indicatore, la presenza di un database, di chiavi o di allegati blocca l’avvio per evitare sovrascritture. Per provare un nuovo insieme di esempi usa un volume nuovo.

Con la base appena costruita puoi verificare pacchetti, accesso e persistenza delle richieste dopo il riavvio.

```bash
docker buildx build --builder default --load --build-arg BASE=regia:verifica -f deploy/Dockerfile.demo -t regia:demo .
scripts/check-demo-image.sh regia:demo regia:verifica
grype docker:regia:demo --by-cve
```

## Codice sorgente (AGPL-3.0 §13)

Ogni pagina mostra «Regia <versione> · Codice sorgente». Il link porta al commit in esecuzione, letto da `GET /api/v1/health` (`version`, `commit`, `source`).
- **Repository:** `REGIA_SOURCE_URL`, di default `https://github.com/ivseb/regia`. Chi offre via rete una versione modificata lo punta al proprio repository, con il codice di quella versione.
- **Commit:** quello passato in compilazione (`-X main.commit=…`, `make build` usa `git rev-parse --short HEAD`). Se non è un hash, il link porta alla pagina del repository.

## Nomi storici nel database

Il database del Postgres incluso si chiama `mytrack` e i ruoli `mytrack_owner` e `mytrack_app`: vengono dal nome di lavoro del progetto. Stanno nelle migrazioni già applicate e nei dati delle istanze esistenti, quindi non cambiano col nome del prodotto. Con un Postgres esterno (`DATABASE_URL`) il ruolo applicativo resta `mytrack_app`.
