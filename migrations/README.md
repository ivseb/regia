# Aggiornare lo schema

Il binario incorpora i file SQL di questa cartella. All'avvio il [motore di migrazione](../internal/platform/db/migrate.go) confronta nome e SHA-256 con `schema_migrations` e applica i file mancanti in ordine sotto un lock PostgreSQL.

- Per ogni modifica aggiungi una migrazione numerata e compatibile con la versione precedente durante il rilascio.
- Conserva nome e contenuto dei file distribuiti. Accorpare lo storico romperebbe la verifica degli aggiornamenti delle installazioni esistenti.
- Verifica sia un database vuoto sia una copia della versione precedente. Controlla il secondo riavvio, i dati preesistenti e l'isolamento tra organizzazioni. Verifica il backup prima di procedere.
- Per gli indici concorrenti consulta la direttiva `NoTransaction` nel motore e verifica la ripresa dopo interruzione.

Le migrazioni descrivono l'evoluzione dello schema. Per trovare le regole applicative parti dai moduli in `internal/modules` e dagli endpoint in `internal/api`.
