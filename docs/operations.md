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

**Tornare indietro.** Le versioni precedenti restano nella storia del processo. In «Inizia da qui» → Cosa è applicato i tre processi risultano «modificati»: **Ripristina** li riporta alla versione di partenza, come nuova versione, dopo aver mostrato cosa cambia. I tipi di valutazione sul progetto si archiviano da Configurazione → Valutazioni. Dettagli in [Valutazioni](assessments.md) e in [development/project-assessments.md](development/project-assessments.md).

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
- **Controllo di salute:** su `/healthz` (`wget` di busybox), con 120 secondi di avvio per `initdb`, migrazioni e backup automatico.
- **Processo 1:** `tini`. Inoltra SIGTERM a regia, che chiude le richieste (fino a 20 s) e poi ferma Postgres (fino a 20 s). Il default di Docker è 10 secondi: usa `--stop-timeout 60` o `stop_grace_period: 60s` in compose. Un arresto troppo breve fa ripartire Postgres in modalità di recupero.
- **Ripristino in un volume nuovo:**

  ```bash
  docker run --rm -v ./backups-regia:/backups:ro -v regia-nuovo:/data regia restore --in /backups/<file>
  ```

**Dimensione dell'immagine** (misurata il 2026-11-24 con Docker 29 su arm64):

| immagine | su disco | compressa (scaricata) |
| --- | --- | --- |
| prima: base `pgvector/pgvector:pg18` (Debian) | 695 MB | 167 MB |
| dopo: Alpine, con pgvector | 92 MB | 24,6 MB |
| dopo: Alpine, `PGVECTOR=false` | 91 MB | 24,5 MB |

Il binario di Regia pesa 19 MB. pgvector aggiunge appena 255 KB: per questo è incluso di default, e la variante senza serve solo a chi non vuole l'estensione.

## Codice sorgente (AGPL-3.0 §13)

Ogni pagina mostra «Regia <versione> · Codice sorgente». Il link porta al commit in esecuzione, letto da `GET /api/v1/health` (`version`, `commit`, `source`).
- **Repository:** `REGIA_SOURCE_URL`, di default `https://github.com/ivseb/regia`. Chi offre via rete una versione modificata lo punta al proprio repository, con il codice di quella versione.
- **Commit:** quello passato in compilazione (`-X main.commit=…`, `make build` usa `git rev-parse --short HEAD`). Se non è un hash, il link porta alla pagina del repository.

## Nomi storici nel database

Il database del Postgres incluso si chiama `mytrack` e i ruoli `mytrack_owner` e `mytrack_app`: vengono dal nome di lavoro del progetto. Stanno nelle migrazioni già applicate e nei dati delle istanze esistenti, quindi non cambiano col nome del prodotto. Con un Postgres esterno (`DATABASE_URL`) il ruolo applicativo resta `mytrack_app`.
