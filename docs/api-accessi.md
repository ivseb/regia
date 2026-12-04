# API di identità e accessi

Due API per chi tiene allineate le persone e i loro accessi da fuori: **SCIM 2.0**, con cui l'IdP aziendale crea e sospende le persone e manda i gruppi, e l'**invio dei conti delle applicazioni**, che alimenta la revisione degli accessi. Regole comuni e token: [API per le integrazioni](api.md).

## SCIM 2.0

Per l'IdP (Entra ID, Okta e gli altri che fanno provisioning SCIM). Come si configura passo passo: [Identità aziendale](identita-aziendale.md#scim-20).

**Token.** Non è un token API: è un token `scim_…` che vale solo qui. Si crea in **Configurazione → Persone e accessi → Identità aziendale → Crea token** e si mostra una volta sola. Al massimo 5 token attivi per organizzazione. Un token SCIM non apre nessun'altra API, e un token API non apre SCIM.

```
Authorization: Bearer scim_…
```

**Indirizzo di base:** `https://<istanza>/scim/v2`.

| Metodo e percorso | Cosa fa |
|---|---|
| `GET /scim/v2/ServiceProviderConfig`, `GET /scim/v2/ResourceTypes`, `GET /scim/v2/Schemas` | descrivono cosa Regia supporta |
| `GET /scim/v2/Users`, `POST /scim/v2/Users` | elenco (con `filter`, `startIndex`, `count` fino a 200) e creazione |
| `GET`, `PUT`, `PATCH`, `DELETE /scim/v2/Users/{id}` | lettura, sostituzione, modifica, sospensione |
| `GET /scim/v2/Groups`, `POST /scim/v2/Groups` | elenco e creazione dei gruppi dell'IdP |
| `GET`, `PUT`, `PATCH`, `DELETE /scim/v2/Groups/{id}` | lettura, sostituzione, modifica dei membri, cancellazione |

Cosa succede in Regia:

- **Utente creato:** nasce un membro senza ruoli. Se esiste già un account con quell'email, si riusa.
- **`active: false` o `DELETE`:** il membro è **sospeso**, mai cancellato. Storia e registrazioni restano.
- **`active: true`:** riattivazione, solo se la sospensione era venuta dall'IdP.
- **Gruppi:** entrano tra i gruppi dell'IdP. Contano solo se sono **mappati** su gruppi di Regia nella scheda dell'identità aziendale. SCIM non crea gruppi di Regia e non assegna ruoli.
- **Filtri:** `eq` su `userName`, `externalId`, `emails.value`, `id` per gli utenti; su `displayName`, `externalId`, `id` per i gruppi. Niente operazioni in blocco (bulk).
- **Ultimo amministratore:** se un'operazione lascerebbe l'organizzazione senza amministratori attivi, risponde `409` e non si applica.
- Le risposte sono `application/scim+json`; gli errori seguono lo schema SCIM (`urn:ietf:params:scim:api:messages:2.0:Error`). Corpo massimo 2 MB.
- Ogni operazione finisce nel registro di audit (`scim.user.*`, `scim.group.*`) con il token come autore.

Prova del token:

```bash
curl -fsS "https://regia.azienda.it/scim/v2/Users?count=1" -H "Authorization: Bearer $SCIM_TOKEN"
```

`401` vuol dire token sbagliato o revocato.

## Conti delle applicazioni

Per un connettore o uno script che conosce gli utenti di un'applicazione (un database, un LDAP, la console dell'applicazione). I conti servono alle [campagne di revisione degli accessi](revisione-accessi.md#campagna-sulle-applicazioni): ogni conto con ogni ruolo diventa una voce da rivedere, e una revoca decisa si verifica da sola al prossimo invio.

### `POST /api/v1/access/applications/{app}/accounts`

- **Permesso:** `access.import` («Inviare i conti delle applicazioni»). Non è in nessun ruolo di partenza: crea un ruolo personalizzato con quel solo permesso e dallo al membro tecnico del connettore. Va bene anche `access.review`, il permesso di chi gestisce le revisioni.
- **`{app}`:** l'applicazione del catalogo, con la chiave (`APP-12`), il codice o l'id.
- **Modalità:** `full` (predefinita): chi manca dall'elenco risulta rimosso. `delta`: solo aggiunte e modifiche, chi manca resta com'è.
- Al massimo 50.000 conti per invio, 20 MB.

Corpo JSON:

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/access/applications/APP-12/accounts" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d '{"mode": "full", "accounts": [
        {"account": "mrossi", "email": "mario.rossi@example.com", "name": "Mario Rossi",
         "roles": ["operatore", "admin"], "privileged": true, "last_login_at": "2026-11-02T08:00:00Z"}]}'
```

Oppure lo stesso elenco in CSV, nel corpo (`Content-Type: text/csv`, la modalità in `?mode=delta`) o come campo `file` di un `multipart/form-data` (la modalità nel campo `mode`). Colonne: `utente`, `email`, `nome`, `ruoli` (separati da `|`), `privilegiato`, `ultimo_accesso`, oppure le stesse in inglese (`account`, `email`, `name`, `roles`, `privileged`, `last_login`). Separatore `;` o `,`.

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/access/applications/APP-12/accounts?mode=full" \
  -H 'Content-Type: text/csv' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @conti.csv
```

**Risposta** `200`:

```json
{"import_id": "…", "added": 3, "removed": 1, "changed": 2, "unchanged": 140, "unmatched": 4, "verified": 1, "errors": []}
```

- `unmatched`: conti senza una persona di Regia con la stessa email. Nella pagina dell'applicazione risaltano, insieme ai conti di persone sospese.
- `verified`: revoche decise in una campagna che l'invio conferma applicate (il conto o il ruolo non c'è più).
- `errors`: righe del CSV scartate, con il numero di riga e il motivo.

Errori tipici: `403` senza `access.import`; `415` con un `Content-Type` diverso da JSON, CSV o multipart; `422` `validation.access.import_mode` con una modalità sbagliata, `validation.access.too_many_accounts` oltre 50.000 conti.
