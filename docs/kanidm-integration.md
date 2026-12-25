# Accesso unico con Kanidm

Come far entrare le persone in Regia con [Kanidm](https://kanidm.com), e far arrivare i loro gruppi. Kanidm parla OIDC: la stessa strada vale, con nomi diversi, per gli altri IdP OIDC. Il modello completo (primo accesso, gruppi mappati, sospensioni) è in [Identità aziendale](corporate-identity.md).

Nei comandi: `idm.azienda.it` è il dominio di Kanidm, `regia.azienda.it` quello di Regia, `regia` il nome del client in Kanidm. Sostituiscili con i vostri.

## 1. In Kanidm: gruppo e client

Da un account con i diritti di amministrazione OAuth2 (per esempio `idm_admin`). I comandi seguono la sezione «OAuth2» del manuale di Kanidm.

**Il gruppo di chi può entrare.** Kanidm rilascia i token solo a chi è in un gruppo con una mappa degli scope verso il client:

```bash
kanidm login -D idm_admin
kanidm group create regia_utenti
kanidm group add-members regia_utenti <utente> [<altro-utente> ...]
```

**Il client** (riservato, consigliato: Regia scambia il codice dal server e può tenere un segreto; usa segreto e PKCE insieme):

```bash
kanidm system oauth2 create regia "Regia" https://regia.azienda.it
kanidm system oauth2 add-redirect-url regia https://regia.azienda.it/api/v1/auth/oidc/callback
kanidm system oauth2 update-scope-map regia regia_utenti openid email profile groups
kanidm system oauth2 show-basic-secret regia
```

- `openid` è obbligatorio; `email` serve al collegamento con l'account (`email` ed `email_verified`); `profile` dà il nome; `groups` aggiunge il claim dei gruppi, nella forma `gruppo@dominio`.
- **PKCE:** Kanidm lo chiede sempre e Regia lo usa sempre (`S256`). Non disattivarlo.
- **Firma:** Kanidm firma gli ID token con `ES256`, che Regia accetta. Non serve attivare la crittografia «legacy».
- Il segreto si rigenera con `kanidm system oauth2 reset-basic-secret regia`; poi va aggiornato in Regia.

In alternativa, un **client pubblico** senza segreto, solo PKCE: `kanidm system oauth2 create-public regia "Regia" https://regia.azienda.it`, poi gli stessi `add-redirect-url` e `update-scope-map`. In Regia il segreto resta vuoto.

## 2. In Regia: le variabili dell'istanza

L'accesso unico si configura una volta per l'istanza, con le variabili d'ambiente (chi gestisce l'installazione; vedi [Esercizio](development/fiscal-year.md)). Kanidm ha un issuer per ogni client: `https://<dominio>/oauth2/openid/<client>`.

```bash
REGIA_OIDC_ISSUER=https://idm.azienda.it/oauth2/openid/regia
REGIA_OIDC_CLIENT_ID=regia
REGIA_OIDC_CLIENT_SECRET=<il segreto di show-basic-secret>
REGIA_OIDC_REDIRECT_URL=https://regia.azienda.it/api/v1/auth/oidc/callback
REGIA_OIDC_NAME=Kanidm
REGIA_OIDC_SCOPES="openid email profile groups"
# REGIA_OIDC_ONLY=true     solo dopo aver provato che l'accesso funziona
```

- `REGIA_OIDC_NAME` è l'etichetta del pulsante: «Accedi con Kanidm».
- Dietro un proxy (Traefik, nginx) imposta anche `REGIA_TRUSTED_PROXIES`, così il registro di audit e i limiti vedono l'indirizzo vero di chi entra.
- Riavvia Regia: le variabili si leggono all'avvio. Con valori incoerenti (per esempio l'issuer senza client) Regia non parte e dice quale manca.

## 3. In Regia: l'organizzazione

**Configurazione → Accesso e sicurezza → Accesso aziendale**, con il permesso «Amministrare l'organizzazione»:

1. **Campo dei gruppi:** `groups`. Con **Prova** controlli subito quali gruppi arrivano.
2. **Primo accesso:** se vuoi che chi entra da Kanidm diventi membro da solo, accendi «Crea il membro al primo accesso con l'IdP» e scrivi i **domini email ammessi**. Altrimenti l'account va creato prima, con la stessa email che la persona ha in Kanidm.
3. **Gruppi dell'IdP:** compaiono al primo accesso di qualcuno che ci sta dentro, oppure li scrivi a mano con il nome esatto (`regia_admin@idm.azienda.it`). Mappa ognuno su un **gruppo di Regia**, e dai i ruoli al gruppo di Regia. Un gruppo non mappato non dà nulla.

Kanidm non fa provisioning SCIM verso le applicazioni: i gruppi si leggono dal claim **a ogni accesso**. Per far uscire qualcuno subito, disattivalo in Kanidm: non potrà più entrare, e le sue sessioni in Regia scadono da sole. Chi deve uscire subito anche da Regia lo sospende un amministratore in Persone e accessi.

## 4. Solo accesso unico

Quando l'accesso con Kanidm funziona, `REGIA_OIDC_ONLY=true` toglie il login con la password. Resta solo agli amministratori di piattaforma, come accesso di emergenza se Kanidm non risponde. Il logout di Regia è locale: chiude la sessione di Regia, non quella di Kanidm.

## Come verificare che funziona

```bash
curl -s https://idm.azienda.it/oauth2/openid/regia/.well-known/openid-configuration | jq .issuer
curl -s https://regia.azienda.it/api/v1/auth/oidc/config
```

Il primo restituisce esattamente il valore di `REGIA_OIDC_ISSUER`; il secondo `{"enabled": true, "name": "Kanidm", "password_login": …}`.

Poi:

1. La pagina di accesso mostra «Accedi con Kanidm». Entra con una persona di `regia_utenti`.
2. In **Profilo** si vede l'identità collegata.
3. In **Identità aziendale** i gruppi della persona compaiono tra i gruppi dell'IdP, con il numero di persone.
4. In **Organizzazione → Persone**, per quella persona, «Accessi e incarichi» mostra la catena: gruppo di Kanidm → gruppo di Regia → ruolo.

## Errori tipici

Gli errori dell'accesso tornano alla pagina di accesso con un messaggio:

| Messaggio | Perché | Rimedio |
|---|---|---|
| «La tua identità Kanidm non corrisponde a nessun account Regia…» | nessun account con quell'email, e il primo accesso non è acceso o il dominio non è ammesso | crea il membro con la stessa email, oppure accendi il primo accesso con il dominio giusto |
| «Kanidm non conferma che la tua email è verificata…» | Kanidm non manda `email_verified` | verifica l'email in Kanidm; se l'IdP non manda mai il claim, `REGIA_OIDC_TRUST_EMAIL=true` (mai con `email_verified: false`) |
| «L'account con questa email è già collegato a un'altra identità Kanidm» | l'account è legato a un altro `sub` | un amministratore controlla quale identità è giusta |
| «La richiesta di accesso è scaduta o è partita da un'altra finestra» | sono passati più di 10 minuti, o il cookie si è perso | riprova dalla pagina di accesso |
| «Kanidm non risponde» | issuer sbagliato o Kanidm irraggiungibile da Regia | controlla `REGIA_OIDC_ISSUER` con il primo `curl` qui sopra, dalla macchina di Regia |
| «Accesso annullato» | la persona ha rifiutato, o non è in un gruppo con la mappa degli scope | aggiungila a `regia_utenti` |
| la persona entra ma non ha ruoli | il suo gruppo non è mappato, o il claim `groups` manca | aggiungi `groups` alla scope map e a `REGIA_OIDC_SCOPES`; mappa il gruppo |
| Kanidm risponde «redirect non valido» | l'indirizzo di ritorno non coincide | `add-redirect-url` con lo stesso valore di `REGIA_OIDC_REDIRECT_URL` |
