// Testi dei gruppi di chiavi «roles.guide.», «roles.peopleChange.».
import type { Source } from "../types";

export default {
  // 1. Ruoli: a cosa serve ciascuno, e quelli per le macchine a parte
  "roles.guide.persone": "Ruoli per le persone",
  "roles.guide.machines": "Ruoli per le macchine (token API)",
  "roles.guide.machinesHelp":
    "Servono ai token API delle pipeline e della raccolta delle evidenze: a una persona non servono.",
  "roles.guide.pm":
    "Il project manager non è un ruolo qui: si sceglie in ogni progetto (scheda del progetto, «Persone»). Per lavorarci serve il ruolo «Editor», che dà la possibilità di creare e modificare elementi.",
  "roles.guide.secretary":
    "Presidente, segretario e membri di un comitato non sono ruoli: si scelgono nel comitato (Governance → Organi e sedute).",
  "roles.guide.desc.tenant_admin": "Gestisce persone, ruoli, gruppi, sicurezza e integrazioni; vede e fa tutto.",
  "roles.guide.desc.editor":
    "Crea e modifica richieste, attività, progetti e documenti, e commenta: il ruolo di base di chi lavora.",
  "roles.guide.desc.viewer": "Legge gli elementi dell'organizzazione senza modificarli.",
  "roles.guide.desc.auditor": "Legge gli elementi e il registro di audit, per i controlli.",
  "roles.guide.desc.finance": "Prepara e rivede i budget, registra i costi e vede le tariffe.",
  "roles.guide.desc.requester": "Apre richieste dal portale e segue le proprie.",
  "roles.guide.desc.process_admin": "Configura processi, fasi, gate e regole, e le valutazioni con i questionari.",
  "roles.guide.desc.architect": "Gestisce il catalogo di applicazioni, asset logici e team, e lavora sugli elementi.",
  "roles.guide.desc.portfolio_manager":
    "Configura scorecard, graduatoria e organi di governance; legge il budget delle aree.",
  "roles.guide.desc.campaign_manager":
    "Crea, apre e chiude le campagne con cui si raccolgono le richieste di un anno, con le loro regole.",
  "roles.guide.desc.assessor":
    "Legge, chiede chiarimenti e registra i pareri. Quali pareri dà una persona dipende dal reparto in cui sta.",
  "roles.guide.desc.fields_admin": "Crea e modifica i campi personalizzati.",
  "roles.guide.desc.release_gate": "Per i token API delle pipeline: legge l'esito del gate di rilascio.",
  "roles.guide.desc.pipeline":
    "Per i token API delle pipeline: invia esiti, rilasci, deploy, SBOM e vulnerabilità e chiede il gate.",
  "roles.guide.desc.evidence_collector":
    "Per i token API dei collettori: registra in automatico le evidenze dei controlli.",
  "roles.guide.desc.access_manager": "Lancia e chiude le campagne di revisione degli accessi e applica le revoche.",
  "roles.guide.desc.compliance_officer": "Gestisce cataloghi normativi, controlli ed evidenze della conformità.",
  "roles.guide.desc.devsecops_admin":
    "Decide le regole del gate di rilascio e i tempi di correzione delle vulnerabilità, e approva le eccezioni.",
  "roles.guide.desc.security_ops": "Prende in carico le vulnerabilità e segnala rischi e incidenti.",
  "roles.guide.desc.continuity_manager":
    "Avvia e approva le BIA, pianifica i test di resilienza e configura la continuità.",
  "roles.guide.desc.requirements_admin": "Gestisce cataloghi dei requisiti, baseline e regole delle deroghe.",
  "roles.guide.desc.risk_manager": "Valuta e tratta i rischi, gestisce fornitori ICT e contratti.",
  "roles.guide.desc.incident_manager":
    "Classifica gli incidenti, ne cura la timeline, le notifiche normative e il postmortem.",
  "roles.guide.desc.dpo": "Tiene il registro dei trattamenti e le DPIA, e registra le notifiche al Garante.",
  "roles.guide.desc.test_manager":
    "Scrive i casi di test, organizza il piano in cartelle, pianifica i cicli e configura i test.",
  "roles.guide.desc.tester": "Esegue i test dei cicli passo per passo e apre i bug dai passi falliti.",
  "roles.guide.desc.release_manager":
    "Pianifica i rilasci, collega gli elementi e genera la certificazione del change.",
  "roles.guide.desc.external_reviewer":
    "Persona esterna all'organizzazione: legge tutto in sola lettura, con una scadenza, e non firma.",
  // Compiti su un'unità: valgono sul lavoro dell'unità e delle sotto-unità.
  "roles.guide.desc.unit_read": "Su un'unità: legge il lavoro dell'unità e delle sotto-unità.",
  "roles.guide.desc.unit_business":
    "Su un'unità: legge e commenta il lavoro; sui programmi segue la parte di business.",
  "roles.guide.desc.unit_test": "Su un'unità: legge e commenta il lavoro; sui programmi esegue il collaudo.",
  "roles.guide.desc.unit_delivery":
    "Su un'unità: legge, modifica, ordina e commenta il lavoro; sui programmi lo sviluppa.",
  "roles.guide.desc.unit_coordinate": "Su un'unità: legge il lavoro e ordina il backlog dei team.",
  "roles.guide.desc.unit_rank": "Su un'unità: legge il lavoro e ordina il backlog, senza modificarlo.",
  "roles.guide.desc.unit_manager":
    "Chi guida l'unità: legge, modifica e commenta il lavoro dell'unità e delle sotto-unità.",
  "roles.guide.desc.contributor": "Chi fa parte dell'unità: legge, modifica e commenta il lavoro dell'unità.",
  "roles.guide.desc.company_member":
    "Chi fa parte della società: legge e commenta ciò che è della società e apre richieste. Modifica solo ciò che ha aperto, finché non è preso in carico, e ciò che gli è affidato.",
  // Gestori d'area: il potere viene dall'area che configurano, non da un permesso.
  "roles.guide.desc.config_processes": "Configura i processi: fasi, cancelli e regole.",
  "roles.guide.desc.config_reviews": "Configura modelli e tipi di valutazione.",
  "roles.guide.desc.config_requirements": "Configura i cataloghi dei requisiti.",
  "roles.guide.desc.config_devsecops": "Configura le regole DevSecOps e il gate di rilascio.",
  "roles.guide.desc.config_approvals": "Configura gli iter di approvazione.",
  "roles.guide.desc.config_portal": "Configura le voci del portale delle richieste.",
  "roles.guide.desc.config_governance": "Configura gli organi di governance.",
  "roles.guide.desc.config_organization": "Configura il calendario aziendale: giorni lavorativi e festività.",
  "roles.guide.desc.config_compliance": "Configura cataloghi e controlli della conformità.",
  "roles.guide.desc.config_risks": "Configura il registro dei rischi.",
  "roles.guide.desc.config_continuity": "Configura la continuità operativa.",
  "roles.guide.desc.config_documents": "Configura i modelli di pagina dei documenti di tutti gli spazi.",
  // Ruoli con motivazione (PeopleRoles.tsx, stakeholders.go).
  "roles.peopleChange.changeTitle": "Perché cambi {role}?",
  "roles.peopleChange.removeTitle": "Perché togli {name} dal ruolo {role}?",
  "roles.peopleChange.reasonHelp": "La motivazione resta nella storia della scheda.",
} satisfies Source;
