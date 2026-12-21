# Aggiornare lo schema

Il binario incorpora i file SQL di questa cartella. All'avvio il [motore di migrazione](../internal/platform/db/migrate.go) confronta nome e SHA-256 con `schema_migrations` e applica i file mancanti in ordine sotto un lock PostgreSQL.

- Per ogni modifica aggiungi una migrazione numerata, con nome in inglese, compatibile con la versione precedente durante il rilascio.
- Una migrazione distribuita non si modifica più: nome e contenuto restano quelli. Lo controlla `scripts/check-migrations.mjs` (in `make vet` e in CI).
- Verifica sia un database vuoto sia una copia della versione precedente. Controlla il secondo riavvio, i dati preesistenti e l'isolamento tra organizzazioni. Verifica il backup prima di procedere.
- Una migrazione nuova ha un numero più alto di tutte le altre. Fa eccezione la correzione che deve girare prima di una migrazione già distribuita, perché quella si ferma su certi dati: si numera prima e porta `-- regia:out-of-order` in testa. Il motore applica le migrazioni mancanti nel loro ordine anche dove le successive ci sono già.
- Per le nuove tabelle concedi esplicitamente a `mytrack_app` i soli privilegi necessari dopo aver attivato la RLS. Per una tabella partizionata concedili solo sulla madre. Le partizioni figlie devono restare senza privilegi diretti, anche sulle singole colonne. Crea le partizioni con il proprietario delle migrazioni, che dalla 0582 non concede più privilegi automatici sulle nuove tabelle.
- Per gli indici concorrenti consulta la direttiva `NoTransaction` nel motore e verifica la ripresa dopo interruzione.

## La base accorpata

`0000_baseline.sql` contiene lo schema prodotto da tutte le migrazioni elencate in `squashed.txt` (versione e SHA-256 del file originale, una per riga). Il motore la usa così:

- **database vuoto:** esegue la base e segna come applicate tutte le versioni accorpate;
- **database che ha già tutte le versioni accorpate:** segna solo la base, senza eseguirla; se la base era già segnata e poi è stata accorpata di nuovo, ne aggiorna soltanto il checksum;
- **database a metà:** si ferma e dice quale versione installare prima. Un'installazione ferma a una versione più vecchia dell'ultima accorpata passa prima da una release che la contiene, poi aggiorna.

I backup restano compatibili: le versioni accorpate contano tra quelle note al binario. Un backup fermo a metà dello storico accorpato si ripristina con una release precedente all'accorpamento.

Per accorpare di nuovo, quando tutte le installazioni hanno applicato le migrazioni da accorpare, lancia `scripts/squash-migrations.sh`: costruisce la base su un Postgres temporaneo, la confronta con lo schema ottenuto dalle migrazioni e aggiorna `squashed.txt`. Le righe di `squashed.txt` non si tolgono e non si cambiano.

Le migrazioni descrivono l'evoluzione dello schema. Per trovare le regole applicative parti dai moduli in `internal/modules` e dagli endpoint in `internal/api`.
