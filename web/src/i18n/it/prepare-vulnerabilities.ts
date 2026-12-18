// «Prepara le vulnerabilità» (pages/vulnerabilities/Prepare.tsx; internal/modules/devsecops/prepare.go):
// la lista di controllo per applicazione di quello che serve perché Regia veda e governi le vulnerabilità.
import type { Source } from "../types";

export default {
  "prepare.completati": "Passi completati · {n} di {total}",
  "prepare.visibili": "Applicazioni visualizzate · {shown} di {total}",
  "prepare.link": "Prepara le vulnerabilità",
  "prepare.titolo": "Prepara le vulnerabilità",
  "prepare.intro":
    "La ricezione delle scansioni è indipendente dai connettori. I cinque controlli per applicazione indicano anche se sono pronte la lettura del repository e le azioni automatiche, entrambe facoltative.",
  "prepare.torna": "Torna alle vulnerabilità",
  "prepare.configurazione": "Regole delle vulnerabilità",
  "prepare.indice.d":
    "Applicazione per applicazione, cosa manca perché Regia veda e governi le vulnerabilità, e dove farlo.",
  "prepare.indice.k": "vulnerabilità sbom scansione repository github gitea gitlab renovate azioni ci",
  "prepare.cosaFare": "Far arrivare in Regia le vulnerabilità delle applicazioni",
  "prepare.cosaFare.h":
    "«Prepara le vulnerabilità» dice, applicazione per applicazione, il passo che manca e porta dove si fa.",
  "prepare.config.spiega":
    "Non sai da dove cominciare? La pagina «Prepara le vulnerabilità» dice, applicazione per applicazione, cosa manca e dove farlo.",

  "prepare.riepilogo.titolo": "In sintesi",
  "prepare.riepilogo.pronte": {
    one: "{ready} su {count} applicazione è pronta",
    other: "{ready} su {count} applicazioni sono pronte",
  },
  "prepare.riepilogo.manca": {
    one: "Il passo che manca più spesso: «{step}» ({count} applicazione)",
    other: "Il passo che manca più spesso: «{step}» ({count} applicazioni)",
  },
  "prepare.riepilogo.tutto_fatto": "Non manca niente: tutte le applicazioni sono pronte.",
  "prepare.troncato": "Sono mostrate le prime {max} applicazioni: usa il filtro per team per vedere le altre.",

  "prepare.filtri": "Filtri",
  "prepare.filtro.team": "Team",
  "prepare.filtro.tutti": "Tutti i team",
  "prepare.filtro.senza_team": "Senza team",
  "prepare.filtro.da_fare": "Solo quelle con qualcosa da fare",
  "prepare.vuoto":
    "Nessuna applicazione ha ancora servizi associati. Puoi inviare i primi dati dalla pipeline e collegare il servizio al catalogo in seguito.",
  "prepare.vuoto_filtro": "Nessuna applicazione con questi filtri.",
  "prepare.collega_github": "Collega GitHub",
  "prepare.collega_gitea": "Collega Gitea",
  "prepare.collega_gitlab": "Collega GitLab",

  "prepare.pronta": "Pronta",
  "prepare.prossimo": "Prossimo passo: {step}",
  "prepare.senza_team": "senza team",
  "prepare.servizi": { one: "{count} servizio", other: "{count} servizi" },
  "prepare.nel_servizio": "Nel servizio {service}.",
  "prepare.passi": "Passi di {app}",

  "prepare.stato.done": "Fatto",
  "prepare.stato.todo": "Da fare",
  "prepare.stato.na": "Non serve ora",

  "prepare.passo.connected": "Repository collegato",
  "prepare.passo.release_scan": "SBOM e scansione al rilascio",
  "prepare.passo.weekly_scan": "Scansione settimanale",
  "prepare.passo.actions": "Azioni consentite approvate",
  "prepare.passo.renovate": "Aggiornamenti automatici come la politica",

  "prepare.serve.connected":
    "A cosa serve: Regia legge dal repository i rilasci e quello che la pipeline produce, e sa a quale applicazione appartiene.",
  "prepare.serve.release_scan":
    "A cosa serve: a ogni rilascio la pipeline pubblica l'elenco dei componenti (SBOM) e la scansione delle vulnerabilità; così Regia sa cosa c'è in produzione.",
  "prepare.serve.weekly_scan":
    "A cosa serve: le vulnerabilità nuove vengono scoperte dopo il rilascio. Una scansione ogni settimana della versione in produzione le fa arrivare in Regia senza aspettare il rilascio successivo.",
  "prepare.serve.actions":
    "A cosa serve: dalla vulnerabilità si può chiedere «Rilancia l'analisi» o «Prepara la correzione», e Regia le avvia nel CI, mai in produzione.",
  "prepare.serve.renovate":
    "A cosa serve: il robot degli aggiornamenti delle dipendenze segue le regole decise per tutti (attesa prima di aggiornare, cosa si unisce da solo).",

  "prepare.motivo.connected.confirmed": "Il repository {repo} è collegato e confermato.",
  "prepare.motivo.connected.not_confirmed":
    "L'integrazione vede il repository {repo}, ma nessuno ha ancora confermato a quale applicazione appartiene.",
  "prepare.motivo.connected.not_found": "Nessuna integrazione vede il repository di questo servizio.",
  "prepare.motivo.connected.no_integration": "Non c'è ancora nessuna integrazione con GitHub, Gitea o GitLab.",
  "prepare.motivo.release_scan.received": "Regia ha ricevuto SBOM e scansione di un rilascio.",
  "prepare.motivo.release_scan.profile_ready":
    "Il profilo della pipeline legge già SBOM e scansione dal rilascio: arriveranno con il prossimo rilascio.",
  "prepare.motivo.release_scan.pipeline_missing": "La pipeline non pubblica ancora SBOM e scansione con il rilascio.",
  "prepare.motivo.weekly_scan.recent": "L'ultima scansione settimanale è del {day}.",
  "prepare.motivo.weekly_scan.stale": "L'ultima scansione settimanale è del {day}: più di {days} giorni fa.",
  "prepare.motivo.weekly_scan.never": "Finora sono arrivate solo le scansioni fatte al rilascio.",
  "prepare.motivo.weekly_scan.no_scan": "Non è ancora arrivata nessuna scansione, né al rilascio né settimanale.",
  "prepare.motivo.actions.ready": "Le due azioni sono pronte.",
  "prepare.motivo.actions.none": "Da aggiungere al catalogo per questo servizio: {azioni}.",
  "prepare.motivo.actions.e": " e ",
  "prepare.motivo.actions.gia_pronta": "{azioni} invece è già pronta: manca solo l'altra.",
  "prepare.motivo.actions.read_only":
    "Per {azioni} Regia può solo leggere: manca la credenziale per avviare (su GitHub è la App «Regia (azioni)»).",
  "prepare.motivo.actions.unapproved": "La sicurezza non ha ancora approvato il file del workflow di {azioni}.",
  "prepare.motivo.actions.blocked": "Il file del workflow di {azioni} è cambiato: la sicurezza deve riapprovarlo.",
  "prepare.motivo.actions.needs_repository": "Serve prima il repository del servizio.",
  "prepare.motivo.renovate.aligned": "Il file di Renovate del repository segue la politica.",
  "prepare.motivo.renovate.unknown": "Regia non ha ancora letto il file di Renovate del repository.",
  "prepare.motivo.renovate.missing": "Regia ha letto il repository il {read}: non c'è un file di Renovate.",
  "prepare.motivo.renovate.dependabot":
    "Dal repository arrivano pull request di Dependabot: per gli aggiornamenti usa Dependabot.",
  "prepare.motivo.renovate.different": "Il file di Renovate del repository è diverso da quello della politica.",
  "prepare.motivo.renovate.invalid": "Il file di Renovate del repository non è leggibile.",
  "prepare.motivo.renovate.needs_repository": "Serve prima il repository del servizio.",

  "prepare.azione.collega_repository": "Collega il repository",
  "prepare.azione.collega_su": "Collega il repository su {name}",
  "prepare.azione.pipeline": "Proponi la modifica della pipeline",
  "prepare.azione.token": "Crea il token per il CI",
  "prepare.azione.azioni": "Configura le azioni consentite",
  "prepare.azione.renovate": "Apri gli aggiornamenti del servizio",
  "prepare.chiedi.connected": "Collegare i repository spetta a un amministratore.",
  "prepare.chiedi.release_scan": "Proporre la modifica della pipeline spetta a chi configura DevSecOps.",
  "prepare.chiedi.weekly_scan": "Il token per il CI lo crea chi può inviare dati a Regia (permesso devsecops.write).",
  "prepare.chiedi.actions": "Approvare le azioni consentite spetta alla sicurezza.",

  "prepare.tecnici": "Dettagli tecnici",
  "prepare.tec.integrazione": "Integrazione",
  "prepare.tec.repository": "Repository",
  "prepare.tec.associazione": "Associazione",
  "prepare.tec.profilo": "Profilo della pipeline",
  "prepare.tec.profilo_nessuno": "nessuno",
  "prepare.tec.legge": "Legge dal rilascio",
  "prepare.tec.legge_sbom": "SBOM",
  "prepare.tec.legge_scansione": "scansione",
  "prepare.tec.legge_niente": "niente",
  "prepare.tec.ultimo_rilascio": "Ultimo rilascio",
  "prepare.tec.ricevuti": "Al rilascio",
  "prepare.tec.ultima_scansione": "Ultima scansione",
  "prepare.tec.ultima_periodica": "Ultima scansione periodica",
  "prepare.tec.rescan": "Rilancia l'analisi",
  "prepare.tec.prepare_fix": "Prepara la correzione",
  "prepare.tec.renovate": "Confronto di Renovate",
  "prepare.tec.pull_request": "Pull request",
  "prepare.tec.letto": "Ultima lettura del repository",
  "prepare.tec.dependabot": "Pull request di Dependabot",
  "prepare.tec.pull_request_si": "la apre il connettore",
  "prepare.tec.pull_request_no": "il file si copia a mano",
  "prepare.tec.si": "sì",
  "prepare.tec.no": "no",
  "prepare.tec.mai": "mai",
  "prepare.tec.periodica_spiega":
    "Conta come settimanale una scansione fatta più di 12 ore dopo il rilascio della stessa versione.",

  "prepare.per_servizio": "Dettaglio per servizio",
  "prepare.col.applicazione": "Applicazione",
  "prepare.stato_breve.done": "fatto",
  "prepare.stato_breve.todo": "da fare",
  "prepare.stato_breve.na": "non serve",
  "prepare.apri_passi": "mostra i passi",
  "prepare.chiudi_passi": "nascondi i passi",
  "prepare.col.servizio": "Servizio",

  "prepare.pezzo.titolo": "Il pezzo da incollare nella tua pipeline",
  "prepare.pezzo.intro":
    "Lo stesso comando (regia-ci scan) manda a Regia SBOM e vulnerabilità: va bene sia al rilascio sia per la scansione settimanale, che decide il CI (per esempio ogni lunedì).",
  "prepare.pezzo.sistema": "Sistema di CI",
  "prepare.pezzo.sistema.altro": "Altro (con Docker)",
  "prepare.pezzo.sistema.curl": "curl e jq",
  "prepare.pezzo.copia": "Copia",
  "prepare.pezzo.copiato": "Copiato negli appunti",
  "prepare.pezzo.non_provato":
    "Scritto seguendo la documentazione di {sistema}: se qualcosa non torna, «regia-ci info» dice cosa ha riconosciuto.",
  "prepare.pezzo.token":
    "Il token si crea da Profilo → Token API, con il permesso «Inviare i dati delle pipeline»: mettilo nel segreto REGIA_TOKEN del tuo sistema, mai nel file.",
  "prepare.pezzo.guida": "La guida completa alla pipeline",
} satisfies Source;
