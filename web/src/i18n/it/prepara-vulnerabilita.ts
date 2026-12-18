// «Prepara le vulnerabilità» (pages/vulnerabilities/Prepare.tsx; internal/modules/devsecops/prepare.go):
// la lista di controllo per applicazione di quello che serve perché Regia veda e governi le vulnerabilità.
import type { Source } from "../types";

export default {
  "prepara.completati": "Passi completati · {n} di {total}",
  "prepara.visibili": "Applicazioni visualizzate · {shown} di {total}",
  "prepara.link": "Prepara le vulnerabilità",
  "prepara.titolo": "Prepara le vulnerabilità",
  "prepara.intro":
    "La ricezione delle scansioni è indipendente dai connettori. I cinque controlli per applicazione indicano anche se sono pronte la lettura del repository e le azioni automatiche, entrambe facoltative.",
  "prepara.torna": "Torna alle vulnerabilità",
  "prepara.configurazione": "Regole delle vulnerabilità",
  "prepara.indice.d":
    "Applicazione per applicazione, cosa manca perché Regia veda e governi le vulnerabilità, e dove farlo.",
  "prepara.indice.k": "vulnerabilità sbom scansione repository github gitea gitlab renovate azioni ci",
  "prepara.cosaFare": "Far arrivare in Regia le vulnerabilità delle applicazioni",
  "prepara.cosaFare.h":
    "«Prepara le vulnerabilità» dice, applicazione per applicazione, il passo che manca e porta dove si fa.",
  "prepara.config.spiega":
    "Non sai da dove cominciare? La pagina «Prepara le vulnerabilità» dice, applicazione per applicazione, cosa manca e dove farlo.",

  "prepara.riepilogo.titolo": "In sintesi",
  "prepara.riepilogo.pronte": {
    one: "{ready} su {count} applicazione è pronta",
    other: "{ready} su {count} applicazioni sono pronte",
  },
  "prepara.riepilogo.manca": {
    one: "Il passo che manca più spesso: «{step}» ({count} applicazione)",
    other: "Il passo che manca più spesso: «{step}» ({count} applicazioni)",
  },
  "prepara.riepilogo.tutto_fatto": "Non manca niente: tutte le applicazioni sono pronte.",
  "prepara.troncato": "Sono mostrate le prime {max} applicazioni: usa il filtro per team per vedere le altre.",

  "prepara.filtri": "Filtri",
  "prepara.filtro.team": "Team",
  "prepara.filtro.tutti": "Tutti i team",
  "prepara.filtro.senza_team": "Senza team",
  "prepara.filtro.da_fare": "Solo quelle con qualcosa da fare",
  "prepara.vuoto":
    "Nessuna applicazione ha ancora servizi associati. Puoi inviare i primi dati dalla pipeline e collegare il servizio al catalogo in seguito.",
  "prepara.vuoto_filtro": "Nessuna applicazione con questi filtri.",
  "prepara.collega_github": "Collega GitHub",
  "prepara.collega_gitea": "Collega Gitea",
  "prepara.collega_gitlab": "Collega GitLab",

  "prepara.pronta": "Pronta",
  "prepara.prossimo": "Prossimo passo: {step}",
  "prepara.senza_team": "senza team",
  "prepara.servizi": { one: "{count} servizio", other: "{count} servizi" },
  "prepara.nel_servizio": "Nel servizio {service}.",
  "prepara.passi": "Passi di {app}",

  "prepara.stato.done": "Fatto",
  "prepara.stato.todo": "Da fare",
  "prepara.stato.na": "Non serve ora",

  "prepara.passo.connected": "Repository collegato",
  "prepara.passo.release_scan": "SBOM e scansione al rilascio",
  "prepara.passo.weekly_scan": "Scansione settimanale",
  "prepara.passo.actions": "Azioni consentite approvate",
  "prepara.passo.renovate": "Aggiornamenti automatici come la politica",

  "prepara.serve.connected":
    "A cosa serve: Regia legge dal repository i rilasci e quello che la pipeline produce, e sa a quale applicazione appartiene.",
  "prepara.serve.release_scan":
    "A cosa serve: a ogni rilascio la pipeline pubblica l'elenco dei componenti (SBOM) e la scansione delle vulnerabilità; così Regia sa cosa c'è in produzione.",
  "prepara.serve.weekly_scan":
    "A cosa serve: le vulnerabilità nuove vengono scoperte dopo il rilascio. Una scansione ogni settimana della versione in produzione le fa arrivare in Regia senza aspettare il rilascio successivo.",
  "prepara.serve.actions":
    "A cosa serve: dalla vulnerabilità si può chiedere «Rilancia l'analisi» o «Prepara la correzione», e Regia le avvia nel CI, mai in produzione.",
  "prepara.serve.renovate":
    "A cosa serve: il robot degli aggiornamenti delle dipendenze segue le regole decise per tutti (attesa prima di aggiornare, cosa si unisce da solo).",

  "prepara.motivo.connected.confirmed": "Il repository {repo} è collegato e confermato.",
  "prepara.motivo.connected.not_confirmed":
    "L'integrazione vede il repository {repo}, ma nessuno ha ancora confermato a quale applicazione appartiene.",
  "prepara.motivo.connected.not_found": "Nessuna integrazione vede il repository di questo servizio.",
  "prepara.motivo.connected.no_integration": "Non c'è ancora nessuna integrazione con GitHub, Gitea o GitLab.",
  "prepara.motivo.release_scan.received": "Regia ha ricevuto SBOM e scansione di un rilascio.",
  "prepara.motivo.release_scan.profile_ready":
    "Il profilo della pipeline legge già SBOM e scansione dal rilascio: arriveranno con il prossimo rilascio.",
  "prepara.motivo.release_scan.pipeline_missing": "La pipeline non pubblica ancora SBOM e scansione con il rilascio.",
  "prepara.motivo.weekly_scan.recent": "L'ultima scansione settimanale è del {day}.",
  "prepara.motivo.weekly_scan.stale": "L'ultima scansione settimanale è del {day}: più di {days} giorni fa.",
  "prepara.motivo.weekly_scan.never": "Finora sono arrivate solo le scansioni fatte al rilascio.",
  "prepara.motivo.weekly_scan.no_scan": "Non è ancora arrivata nessuna scansione, né al rilascio né settimanale.",
  "prepara.motivo.actions.ready": "Le due azioni sono pronte.",
  "prepara.motivo.actions.none": "Da aggiungere al catalogo per questo servizio: {azioni}.",
  "prepara.motivo.actions.e": " e ",
  "prepara.motivo.actions.gia_pronta": "{azioni} invece è già pronta: manca solo l'altra.",
  "prepara.motivo.actions.read_only":
    "Per {azioni} Regia può solo leggere: manca la credenziale per avviare (su GitHub è la App «Regia (azioni)»).",
  "prepara.motivo.actions.unapproved": "La sicurezza non ha ancora approvato il file del workflow di {azioni}.",
  "prepara.motivo.actions.blocked": "Il file del workflow di {azioni} è cambiato: la sicurezza deve riapprovarlo.",
  "prepara.motivo.actions.needs_repository": "Serve prima il repository del servizio.",
  "prepara.motivo.renovate.aligned": "Il file di Renovate del repository segue la politica.",
  "prepara.motivo.renovate.unknown": "Regia non ha ancora letto il file di Renovate del repository.",
  "prepara.motivo.renovate.missing": "Regia ha letto il repository il {read}: non c'è un file di Renovate.",
  "prepara.motivo.renovate.dependabot":
    "Dal repository arrivano pull request di Dependabot: per gli aggiornamenti usa Dependabot.",
  "prepara.motivo.renovate.different": "Il file di Renovate del repository è diverso da quello della politica.",
  "prepara.motivo.renovate.invalid": "Il file di Renovate del repository non è leggibile.",
  "prepara.motivo.renovate.needs_repository": "Serve prima il repository del servizio.",

  "prepara.azione.collega_repository": "Collega il repository",
  "prepara.azione.collega_su": "Collega il repository su {name}",
  "prepara.azione.pipeline": "Proponi la modifica della pipeline",
  "prepara.azione.token": "Crea il token per il CI",
  "prepara.azione.azioni": "Configura le azioni consentite",
  "prepara.azione.renovate": "Apri gli aggiornamenti del servizio",
  "prepara.chiedi.connected": "Collegare i repository spetta a un amministratore.",
  "prepara.chiedi.release_scan": "Proporre la modifica della pipeline spetta a chi configura DevSecOps.",
  "prepara.chiedi.weekly_scan": "Il token per il CI lo crea chi può inviare dati a Regia (permesso devsecops.write).",
  "prepara.chiedi.actions": "Approvare le azioni consentite spetta alla sicurezza.",

  "prepara.tecnici": "Dettagli tecnici",
  "prepara.tec.integrazione": "Integrazione",
  "prepara.tec.repository": "Repository",
  "prepara.tec.associazione": "Associazione",
  "prepara.tec.profilo": "Profilo della pipeline",
  "prepara.tec.profilo_nessuno": "nessuno",
  "prepara.tec.legge": "Legge dal rilascio",
  "prepara.tec.legge_sbom": "SBOM",
  "prepara.tec.legge_scansione": "scansione",
  "prepara.tec.legge_niente": "niente",
  "prepara.tec.ultimo_rilascio": "Ultimo rilascio",
  "prepara.tec.ricevuti": "Al rilascio",
  "prepara.tec.ultima_scansione": "Ultima scansione",
  "prepara.tec.ultima_periodica": "Ultima scansione periodica",
  "prepara.tec.rescan": "Rilancia l'analisi",
  "prepara.tec.prepare_fix": "Prepara la correzione",
  "prepara.tec.renovate": "Confronto di Renovate",
  "prepara.tec.pull_request": "Pull request",
  "prepara.tec.letto": "Ultima lettura del repository",
  "prepara.tec.dependabot": "Pull request di Dependabot",
  "prepara.tec.pull_request_si": "la apre il connettore",
  "prepara.tec.pull_request_no": "il file si copia a mano",
  "prepara.tec.si": "sì",
  "prepara.tec.no": "no",
  "prepara.tec.mai": "mai",
  "prepara.tec.periodica_spiega":
    "Conta come settimanale una scansione fatta più di 12 ore dopo il rilascio della stessa versione.",

  "prepara.per_servizio": "Dettaglio per servizio",
  "prepara.col.applicazione": "Applicazione",
  "prepara.stato_breve.done": "fatto",
  "prepara.stato_breve.todo": "da fare",
  "prepara.stato_breve.na": "non serve",
  "prepara.apri_passi": "mostra i passi",
  "prepara.chiudi_passi": "nascondi i passi",
  "prepara.col.servizio": "Servizio",

  "prepara.pezzo.titolo": "Il pezzo da incollare nella tua pipeline",
  "prepara.pezzo.intro":
    "Lo stesso comando (regia-ci scan) manda a Regia SBOM e vulnerabilità: va bene sia al rilascio sia per la scansione settimanale, che decide il CI (per esempio ogni lunedì).",
  "prepara.pezzo.sistema": "Sistema di CI",
  "prepara.pezzo.sistema.altro": "Altro (con Docker)",
  "prepara.pezzo.sistema.curl": "curl e jq",
  "prepara.pezzo.copia": "Copia",
  "prepara.pezzo.copiato": "Copiato negli appunti",
  "prepara.pezzo.non_provato":
    "Scritto seguendo la documentazione di {sistema}: se qualcosa non torna, «regia-ci info» dice cosa ha riconosciuto.",
  "prepara.pezzo.token":
    "Il token si crea da Profilo → Token API, con il permesso «Inviare i dati delle pipeline»: mettilo nel segreto REGIA_TOKEN del tuo sistema, mai nel file.",
  "prepara.pezzo.guida": "La guida completa alla pipeline",
} satisfies Source;
