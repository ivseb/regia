// Identità aziendale: Configurazione → Accesso e sicurezza → Accesso aziendale (OIDC, gruppi dell'IdP, SCIM).
import type { Source } from "../types";

export default {
  "identity.sim.title": "Simula un cambio di gruppo",
  "identity.sim.intro":
    "Scegli una persona attiva. Indica il gruppo da lasciare, quello di ingresso o entrambi per un trasferimento. Puoi provare una mappatura ipotetica verso un gruppo locale. La directory aziendale resta scollegata dalla prova.",
  "identity.sim.filter": "Cerca per nome o email",
  "identity.sim.member": "Persona da verificare",
  "identity.sim.choose": "Scegli una persona",
  "identity.sim.skip": "Nessuna variazione",
  "identity.sim.from": "Esce da",
  "identity.sim.to": "Entra in",
  "identity.sim.hypothesis": "Ipotesi",
  "identity.sim.check": "Simula variazione",
  "identity.sim.unchanged": "Anteprima completata. Nessuna modifica salvata.",
  "identity.sim.noAdmin": "Impossibile applicare questa variazione. Manca un amministratore attivo.",
  "identity.sim.added": "Permessi acquisiti",
  "identity.sim.lost": "Permessi persi",
  "identity.sim.addedSources": "Nuovi ruoli e gruppi di origine",
  "identity.sim.lostSources": "Ruoli e gruppi di origine persi",
  "identity.sim.remaining": "Ruoli che rimangono, anche se assegnati localmente",
  "identity.sim.beforeRoles": "Incarichi sugli oggetti prima della variazione",
  "identity.sim.afterRoles": "Incarichi sugli oggetti dopo la variazione",
  "identity.intro":
    "Gli ingressi e i gruppi li governa l'IdP aziendale (Entra ID, Okta, Kanidm). Chi entra da qui non riceve ruoli: solo quelli dei gruppi mappati, e vede soltanto ciò su cui ha un ruolo.",
  "identity.oidcOff":
    "L'accesso unico OIDC non è configurato su questa istanza: la creazione al primo accesso e il campo dei gruppi non hanno effetto finché non si impostano le variabili REGIA_OIDC_*. SCIM funziona comunque.",
  "identity.allMembersWarning":
    "Attenzione: il gruppo «Tutti i membri» ha questi ruoli: {roles}. Li riceve anche chi entra dall'IdP, esterni compresi.",
  "identity.onlyViewer": {
    one: "{count} persona ha come unico ruolo «Lettore» assegnato direttamente, il vecchio default degli inviti: controlla se le serve davvero.",
    other:
      "{count} persone hanno come unico ruolo «Lettore» assegnato direttamente, il vecchio default degli inviti: controlla se serve davvero.",
  },
  "identity.onlyViewerLink": "Vai ai membri",
  "identity.firstLogin": "Primo accesso",
  "identity.provisioning": "Crea il membro al primo accesso con l'IdP",
  "identity.provisioningHelp":
    "Serve un'email verificata dall'IdP con un dominio ammesso, oppure almeno un gruppo dell'IdP mappato qui. Il membro nasce senza ruoli.",
  "identity.domains": "Domini email ammessi",
  "identity.domainsPlaceholder": "esempio.it",
  "identity.domainsHelp": "Uno per riga. Chi ha un altro dominio entra solo se è in un gruppo mappato.",
  "identity.claim": "Campo dei gruppi",
  "identity.claimHelp":
    "Il campo in cui l'accesso aziendale manda i gruppi, di solito groups. Se sta dentro un altro si scrive il percorso, per esempio realm_access.roles; per un elenco di oggetti si aggiunge il campo con il nome, groups[].name. Se arriva solo con uno scope dedicato, aggiungilo a REGIA_OIDC_SCOPES.",
  "identity.saved": "Impostazioni salvate.",
  "identity.groups": "Gruppi aziendali",
  "identity.groupsHelp":
    "I gruppi che arrivano dall'accesso aziendale. Uno conta solo quando un gruppo di Regia lo usa: lo si sceglie nella scheda del gruppo, in Persone → Gruppi.",
  "identity.sourceScim": "Fonte dei gruppi: SCIM (c'è un token attivo). Il campo dei gruppi al login non si usa.",
  "identity.sourceClaim":
    "Fonte dei gruppi: il campo «{claim}» a ogni accesso. Se manca o non si legge, i gruppi non si toccano.",
  "identity.source.scim": "SCIM",
  "identity.source.oidc": "visto al login",
  "identity.source.manual": "scritto a mano",
  "identity.people": { one: "{count} persona", other: "{count} persone" },
  "identity.unmapped": "Nessun gruppo di Regia lo usa.",
  "identity.forget": "Dimentica",
  "identity.forgetConfirm": "Conferma: i gruppi collegati tornano a mano",
  "identity.noGroups":
    "Nessun gruppo ancora: compaiono al primo accesso o dalla prima sincronizzazione SCIM, oppure scrivili qui.",
  "identity.externalId": "Identificativo nell'IdP (nome o object ID)",
  "identity.displayName": "Nome da mostrare",
  "identity.addGroup": "Aggiungi gruppo",
  "identity.scim": "Provisioning SCIM",
  "identity.scimHelp":
    "Con SCIM l'IdP crea le persone, le sospende quando escono e tiene aggiornati i gruppi, senza aspettare il loro accesso. La disattivazione nell'IdP sospende il membro e chiude subito sessioni e token.",
  "identity.scimURL": "URL di base da dare all'IdP",
  "identity.tokens": "Token SCIM",
  "identity.tokenOnce": "Token SCIM: copialo ora, non si mostra più",
  "identity.tokenOnceNote": "Incollalo nell'IdP come token segreto (Bearer).",
  "identity.lastUsed": "usato {when}",
  "identity.neverUsed": "mai usato",
  "identity.revoke": "Revoca",
  "identity.revokeConfirm": "Conferma la revoca",
  "identity.noTokens": "Nessun token: SCIM è spento.",
  "identity.tokenName": "Nome del token (per esempio Entra ID)",
  "identity.newToken": "Crea token",
  "identity.badge.oidc": "dall'IdP",
  "identity.badge.scim": "dalla rubrica aziendale",
  "identity.badge.suspendedIdp": "sospeso dall'IdP",
  "identity.badge.onlyViewer": "solo Lettore",
  "identity.confirmToMember": "Conferma: il ruolo «Richiedente» si toglie",
} satisfies Source;
