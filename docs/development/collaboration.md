# Collaborazione sugli elementi

Commenti con menzioni, allegati e osservatori di un elemento, con le notifiche che ne derivano. È lo strato che ogni scheda (richiesta, story, rischio, change…) riusa per parlare e allegare file. Serve a chi sviluppa una pagina con commenti o allegati, e a chi deve capire dove stanno i file caricati. Le notifiche in sé sono nel nucleo (`internal/engine/notify`).

## Codice
- Pacchetto `internal/modules/collab`:
  - `collab.go`: commenti (`Comments`, `AddComment`, `EditComment`, `DeleteComment`), menzioni (`ResolveMentions`), estratto per le notifiche (`Excerpt`);
  - `attachments.go`: elenco, `PrepareUpload`, `SaveAttachment`, `Download`, `RemoveAttachment`;
  - `files.go`: `FileStore`, deposito dei file su disco per sha256, rilevazione del tipo (`DetectMime`), tipo servito (`ServedType`), nomi (`CleanName`).
- Rotte in `internal/api/collab/collaboration.go` e `internal/api/collab/routes.go`:
  - `GET|POST /api/v1/elements/{id}/comments`, `PATCH|DELETE /api/v1/comments/{id}`;
  - `GET|POST /api/v1/elements/{id}/attachments`, `GET /api/v1/attachments/{id}/content`, `DELETE /api/v1/attachments/{id}`;
  - osservatore di sé: `GET|PUT|DELETE /api/v1/elements/{id}/watch`;
  - osservatori scelti da altri (`internal/api/work/work_manageable.go`): `GET|POST /api/v1/elements/{id}/watchers`, `DELETE /elements/{id}/watchers/{member}`;
  - notifiche: `GET /api/v1/notifications`, `/notifications/count`, `POST /notifications/{id}/read`, `/notifications/read-all`.
- Migrazione: tabelle `comments`, `attachments`, `watchers`, `notifications` in `0001_schema.sql`.
- Web: `web/src/pages/collab/Collaboration.tsx` (`CommentComposer`, `CommentItem`, `Attachments`, `FollowButton`), usato da `ElementPage.tsx` e da altre pagine; client in `web/src/api/collabApi.ts` (`comments`, `addComment`, `editComment`, `deleteComment`, `attachments`, caricamento con `XMLHttpRequest` per mostrare l'avanzamento).
- Configurazione: `REGIA_MAX_UPLOAD_MB` (predefinito 25) in `internal/platform/config/collab.go`; la cartella dei file è `<dati>/files` (`cmd/regia/serve.go`).

## Modello
- **Commento:** `comments` con autore, corpo (JSON con formato `markdown` e le menzioni risolte), testo semplice `body_text`, `edited_at`, `deleted_at`.
- **Allegato:** `attachments` con nome, tipo, dimensione, `sha256`, `storage_key` (`sha256/<hash>`), larghezza e altezza per le immagini, `removed_at`. Può essere legato a un commento.
- **File su disco:** `<cartella>/ab/cd/abcd…`, indirizzato dal contenuto. Due allegati uguali condividono il file.
- **Osservatori:** `watchers`, gestiti da `notify`. Chi commenta, è menzionato o osserva riceve le notifiche.
- **Permessi:** `comment.write` per scrivere commenti; `comment.write` o `element.write` per allegare; la lettura segue quella dell'elemento (`engine.Get`).

## Regole
- **Commento:** non vuoto, al massimo 20 000 caratteri, UTF-8 valido, righe `\r\n` portate a `\n`.
- **Menzioni:** `@Nome Cognome`, fino a quattro parole. Il carattere prima della `@` non deve essere una lettera o una cifra (così le email non contano). Per ogni `@` vince il nome del membro attivo più lungo che combacia, senza distinguere le maiuscole; tra omonimi vince il primo in ordine stabile.
- **Notifiche:** un commento nuovo avvisa i menzionati (`KindMention`) e gli osservatori (`KindComment`, esclusi i già menzionati). Una modifica avvisa solo i menzionati aggiunti. Tutto nella stessa transazione, con storia (`activities`) e audit.
- **Modifica ed eliminazione:** ognuno modifica il proprio commento. Chi amministra può correggere quello di un altro con una motivazione obbligatoria (`engine.RecordByAdmin`), e l'autore viene avvisato. L'eliminazione è logica e toglie anche gli allegati del commento. Può eliminare l'autore o chi ha il permesso `*`.
- **Allegato a un commento:** il commento deve essere dello stesso elemento, dello stesso autore e non eliminato.
- **File:**
  - il limite è `MaxUpload`; sopra il limite la risposta è 413 (`attachment.too_large`);
  - il tipo si rileva dal contenuto, il nome serve solo per i formati che il contenuto non distingue (documenti Office in uno zip, testi);
  - le immagini PNG, JPEG, GIF e WebP sono mostrate in linea; l'SVG no, perché è un documento con script;
  - HTML, XML, SVG e JavaScript si servono sempre come `application/octet-stream`; i testi con `charset=utf-8`;
  - i nomi sono ripuliti: niente cartelle, caratteri di controllo, massimo 200 caratteri, altrimenti «file».
- **Il file non si cancella mai** con l'allegato: l'eliminazione è logica perché può essere un'evidenza.
- **Senza cartella utilizzabile** gli allegati sono disattivati (`Files` nullo) e l'avvio lo registra.

## Prove
- Integrazione: `internal/itest/collab_collaboration_test.go` (`TestCollaboration`), `grc_entities_notifications_test.go` per le notifiche.
- Browser: gli allegati sono esercitati da `web/e2e/knowledge/documents-diagrams.spec.ts` e `documents-figures.spec.ts`; non c'è una prova dedicata ai commenti.
