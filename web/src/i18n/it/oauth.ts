// Collegamento delle app con OAuth al server MCP (pages/admin/ConnectedApps.tsx): pagina del consenso,
// «App collegate» nel profilo, sezione dell'organizzazione e dell'istanza.
import type { Source } from "../types";

export default {
  "oauth.consent.title": "Collegare «{name}» a Regia?",
  "oauth.consent.loadingTitle": "Collegamento di un'app",
  "oauth.consent.errorTitle": "Collegamento non possibile",
  "oauth.consent.goingTitle": "«{name}» collegata",
  "oauth.consent.going": "Torno all'app: puoi chiudere questa pagina quando l'app conferma il collegamento.",
  "oauth.consent.deniedTitle": "Collegamento rifiutato",
  "oauth.consent.denied": "Torno all'app con il rifiuto: non ha nessun accesso a Regia.",
  "oauth.consent.intro":
    "Un'app chiede di lavorare su Regia con il tuo account ({email}) tramite il server MCP: cerca e legge solo quello che vedi tu e, se lo consenti, prepara proposte di modifica che confermi tu.",
  "oauth.consent.app": "App",
  "oauth.consent.appUnverified":
    "È il nome che l'app dichiara di sé: Regia non lo verifica. Continua solo se hai appena avviato tu il collegamento.",
  "oauth.consent.returnTo": "Dopo il consenso torni a",
  "oauth.consent.loopback": "questo computer (un'app installata qui)",
  "oauth.consent.remote": "un servizio su Internet: controlla che sia quello dell'app che stai collegando",
  "oauth.consent.registered": "App registrata il",
  "oauth.consent.organization": "Organizzazione",
  "oauth.consent.noOrg":
    "In nessuna delle tue organizzazioni si possono collegare app: chi amministra deve accendere il server MCP e il collegamento con OAuth.",
  "oauth.consent.reason.suspended": "organizzazione sospesa",
  "oauth.consent.reason.mcpOff": "il server MCP è spento",
  "oauth.consent.reason.oauthOff": "il collegamento con OAuth è spento",
  "oauth.consent.permissions": "Che cosa può fare",
  "oauth.consent.readOnly": "Solo leggere",
  "oauth.consent.readOnlyHelp": "Cerca e legge gli elementi che puoi vedere tu. Non prepara modifiche.",
  "oauth.consent.write": "Leggere e proporre modifiche",
  "oauth.consent.writeHelp":
    "Anche crea, aggiorna, collega, commenta e registra ore come proposte che si applicano solo dopo il tuo sì, e propone casi di test, story e impatti da decidere nell'interfaccia. Sempre con i tuoi permessi.",
  "oauth.consent.writeNotRequested": "L'app ha chiesto solo di leggere.",
  "oauth.consent.writeNoPermission": "In questa organizzazione hai solo permessi di lettura.",
  "oauth.consent.note":
    "Il collegamento vale al massimo un anno e segue i tuoi permessi di adesso. Lo scolleghi quando vuoi dal profilo, in «App collegate».",
  "oauth.consent.allow": "Consenti",
  "oauth.consent.deny": "Rifiuta",
  "oauth.consent.backHome": "Vai a Regia",
  "oauth.consent.error.client":
    "L'app che chiede il collegamento non è registrata o è stata revocata. Ricomincia dall'app.",
  "oauth.consent.error.redirect":
    "L'indirizzo a cui l'app chiede di tornare non è tra quelli che ha registrato: per sicurezza il collegamento si ferma qui.",
  "oauth.consent.error.off":
    "Il collegamento delle app con OAuth è spento in questa istanza di Regia. Puoi usare un token API personale.",
  "oauth.consent.error.tooMany": "Troppe richieste di collegamento da questo indirizzo: riprova fra qualche minuto.",
  "oauth.consent.error.missing": "Manca la richiesta di collegamento: ricomincia dall'app.",
  "oauth.consent.error.request":
    "La richiesta di collegamento dell'app non è valida e Regia non la rimanda all'app. Ricomincia dall'app; se si ripete, segnalalo a chi la sviluppa.",
  "oauth.consent.motivo.pkce": "Motivo: manca la protezione PKCE con il metodo S256, che Regia richiede sempre.",
  "oauth.consent.motivo.scope": "Motivo: l'app chiede permessi che Regia non conosce (ammessi: mcp:read e mcp:write).",
  "oauth.consent.motivo.target":
    "Motivo: l'app chiede l'accesso a una risorsa diversa dal server MCP di questa istanza.",
  "oauth.consent.motivo.responseType": "Motivo: l'app chiede un tipo di risposta diverso dal codice di autorizzazione.",
  "oauth.consent.motivo.other": "Motivo: un parametro della richiesta non è valido.",

  "oauth.apps.title": "App collegate",
  "oauth.apps.text":
    "Le app che hai collegato al server MCP in {org} dando il consenso: Claude, Claude Code, VS Code, Cursor… Lavorano con i tuoi permessi, senza token da copiare. Scollegale quando non ti servono più.",
  "oauth.apps.unavailable":
    "In questa organizzazione il collegamento con OAuth ora non è disponibile: le app collegate non funzionano finché chi amministra non lo riaccende.",
  "oauth.apps.empty":
    "Nessuna app collegata. Per collegarne una dai all'app questo indirizzo: la prima volta apre Regia per l'accesso e il consenso.",
  "oauth.apps.emptyOff": "Nessuna app collegata.",
  "oauth.apps.readOnly": "solo lettura",
  "oauth.apps.write": "lettura e proposte",
  "oauth.apps.returnTo": "torna a {host}",
  "oauth.apps.clientRevoked": "App revocata in questa istanza: non funziona più",
  "oauth.apps.connected": "collegata il {date}",
  "oauth.apps.lastUsed": "usata {when}",
  "oauth.apps.neverUsed": "mai usata",
  "oauth.apps.revoke": "Scollega",
  "oauth.apps.revokeLabel": "Scollega {name}",
  "oauth.apps.confirmRevoke": "Conferma: scollega",

  "oauth.tenant.title": "Collegamento con OAuth",
  "oauth.tenant.intro":
    "Le persone collegano Claude, Claude Code, VS Code o Cursor dando all'app solo l'indirizzo del server MCP: l'app apre Regia, la persona accede (anche con l'accesso unico) e dà il consenso. Niente token da copiare; i token personali restano.",
  "oauth.tenant.enable": "Collegamento con OAuth acceso",
  "oauth.tenant.enableHelp":
    "Spento, le app collegate smettono di funzionare subito e la pagina del consenso non propone questa organizzazione.",
  "oauth.tenant.mcpOff": "Funziona solo quando il server MCP è acceso.",
  "oauth.tenant.instanceOff": "Il superamministratore ha spento l'OAuth del server MCP in tutta l'istanza.",
  "oauth.tenant.registrationOff":
    "La registrazione di app nuove è spenta in questa istanza: si collegano solo quelle già registrate.",
  "oauth.tenant.grants": { one: "{count} app collegata", other: "{count} app collegate" },
  "oauth.tenant.noGrants": "Nessuna app collegata in questa organizzazione.",

  "oauth.platform.title": "OAuth del server MCP",
  "oauth.platform.intro":
    "Regia autorizza da sé le app che si collegano al server MCP: le app si registrano da sole, le persone danno il consenso nella loro organizzazione. Qui spegni tutto o solo la registrazione di app nuove e revochi un'app in tutte le organizzazioni.",
  "oauth.platform.issuer": "Indirizzo dell'authorization server:",
  "oauth.platform.noBaseURL":
    "REGIA_BASE_URL non è impostato: l'indirizzo si ricava da ogni richiesta. In produzione impostalo, così app e token non dipendono dall'intestazione Host.",
  "oauth.platform.enable": "OAuth del server MCP acceso",
  "oauth.platform.enableHelp":
    "Spento, niente metadati né consensi e i token emessi smettono di valere. I token personali restano.",
  "oauth.platform.registration": "Registrazione delle app accesa",
  "oauth.platform.registrationHelp":
    "Le app si registrano da sole (registrazione dinamica), al massimo {max}; una registrata e mai usata si cancella dopo un giorno. Spenta, si collegano solo le app già registrate.",
  "oauth.platform.clients": { one: "{count} app registrata", other: "{count} app registrate" },
  "oauth.platform.noClients": "Nessuna app registrata.",
  "oauth.platform.registered": "registrata il {date}",
  "oauth.platform.grants": { one: "{count} collegamento attivo", other: "{count} collegamenti attivi" },
  "oauth.platform.revoked": "revocata il {date}",
  "oauth.platform.revoke": "Revoca",
  "oauth.platform.revokeLabel": "Revoca {name}",
  "oauth.platform.confirmRevoke": "Conferma: revoca in tutte le organizzazioni",
} satisfies Source;
