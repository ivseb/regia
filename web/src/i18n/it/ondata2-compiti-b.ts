// Seconda verifica per compiti, ondata B: da ogni schermata deve essere ovvio il passo successivo.
// Ruoli con una riga di descrizione e ruoli per le macchine a parte, sostituti in terza persona,
// «Tutta l'area» di Chi approva spiegata, processi senza delega, ruoli dei test, piano dei test
// come cartelle, dipendenze fra applicazioni separate dal resto, continuità nella scheda
// dell'applicazione, titolare della BIA, documento controllato in testa alla pagina e
// «Nuovo documento», «+ Crea» con «Segnala un rischio», applicazione e caso di test.
import type { Source } from "../types";

export default {
  // 1. Ruoli: a cosa serve ciascuno, e quelli per le macchine a parte
  "ondata2.b.ruoli.persone": "Ruoli per le persone",
  "ondata2.b.ruoli.macchine": "Ruoli per le macchine (token API)",
  "ondata2.b.ruoli.macchineAiuto": "Servono ai token API delle pipeline e della raccolta delle evidenze: a una persona non servono.",
  "ondata2.b.ruoli.pm": "Il project manager non è un ruolo qui: si sceglie in ogni progetto (scheda del progetto, «Persone»). Per lavorarci serve il ruolo «Editor», che dà la possibilità di creare e modificare elementi.",
  "ondata2.b.ruoli.segretario": "Presidente, segretario e membri di un comitato non sono ruoli: si scelgono nel comitato (Governance → Organi e sedute).",
  "ondata2.b.ruoli.desc.tenant_admin": "Gestisce persone, ruoli, gruppi, sicurezza e integrazioni; vede e fa tutto.",
  "ondata2.b.ruoli.desc.editor": "Crea e modifica richieste, elementi di lavoro e documenti, e commenta: il ruolo di base di chi lavora.",
  "ondata2.b.ruoli.desc.viewer": "Legge gli elementi dell'organizzazione senza modificarli.",
  "ondata2.b.ruoli.desc.auditor": "Legge gli elementi e il registro di audit, per i controlli.",
  "ondata2.b.ruoli.desc.finance": "Prepara e rivede i budget, registra i costi e vede le tariffe.",
  "ondata2.b.ruoli.desc.requester": "Apre richieste dal portale e segue le proprie.",
  "ondata2.b.ruoli.desc.process_admin": "Configura processi, fasi, gate e regole, e le valutazioni con i questionari.",
  "ondata2.b.ruoli.desc.architect": "Gestisce il catalogo di applicazioni, asset logici e team, e lavora sugli elementi.",
  "ondata2.b.ruoli.desc.portfolio_manager": "Configura scorecard, graduatoria e organi di governance.",
  "ondata2.b.ruoli.desc.assessor": "Membro di un team valutatore: legge, chiede chiarimenti e decide le valutazioni del suo team.",
  "ondata2.b.ruoli.desc.fields_admin": "Crea e modifica i campi personalizzati.",
  "ondata2.b.ruoli.desc.release_gate": "Per i token API delle pipeline: legge l'esito del gate di rilascio.",
  "ondata2.b.ruoli.desc.pipeline": "Per i token API delle pipeline: invia esiti, rilasci, deploy, SBOM e vulnerabilità e chiede il gate.",
  "ondata2.b.ruoli.desc.evidence_collector": "Per i token API dei collettori: registra in automatico le evidenze dei controlli.",
  "ondata2.b.ruoli.desc.access_manager": "Lancia e chiude le campagne di revisione degli accessi e applica le revoche.",
  "ondata2.b.ruoli.desc.compliance_officer": "Gestisce cataloghi normativi, controlli ed evidenze della conformità.",
  "ondata2.b.ruoli.desc.devsecops_admin": "Decide le regole del gate di rilascio e i tempi di correzione delle vulnerabilità, e approva le eccezioni.",
  "ondata2.b.ruoli.desc.security_ops": "Prende in carico le vulnerabilità e segnala rischi e incidenti.",
  "ondata2.b.ruoli.desc.continuity_manager": "Avvia e approva le BIA, pianifica i test di resilienza e configura la continuità.",
  "ondata2.b.ruoli.desc.requirements_admin": "Gestisce cataloghi dei requisiti, baseline e regole delle deroghe.",
  "ondata2.b.ruoli.desc.risk_manager": "Valuta e tratta i rischi, gestisce fornitori ICT e contratti.",
  "ondata2.b.ruoli.desc.incident_manager": "Classifica gli incidenti, ne cura la timeline, le notifiche normative e il postmortem.",
  "ondata2.b.ruoli.desc.dpo": "Tiene il registro dei trattamenti e le DPIA, e registra le notifiche al Garante.",
  "ondata2.b.ruoli.desc.test_manager": "Scrive i casi di test, organizza il piano in cartelle, pianifica i cicli e configura i test.",
  "ondata2.b.ruoli.desc.tester": "Esegue i test dei cicli passo per passo e apre i bug dai passi falliti.",
  "ondata2.b.ruoli.desc.release_manager": "Pianifica i rilasci, collega gli elementi e genera la certificazione del change.",

  // 2. Sostituti nella scheda di un'altra persona
  "ondata2.b.sostituti.ambitoAltro": "Decide al posto di {name} i passi di approvazione che aspettano {name}: richieste, budget, timesheet e gli altri. Non presiede le sedute e non vota al posto di {name} negli organi: per quelli cambia il ruolo in «Organi e sedute».",

  // 3. Responsabili: cosa dà «Tutta l'area»
  "ondata2.b.resp.tutta.approvals": "«Tutta l'area» dà potere su tutti gli iter di approvazione, anche quelli che nasceranno: richieste, progetti, budget, deroghe, gate e gli altri.",
  "ondata2.b.resp.tutta.generico": "«Tutta l'area» dà potere su tutti gli oggetti dell'area, anche quelli che nasceranno.",
  "ondata2.b.resp.tutta.oggi": "Oggi copre: {list}.",
  "ondata2.b.resp.tutta.suggerimento": "Se basta un oggetto solo, scegli «Un solo oggetto».",

  // 4. Processi senza delega
  "ondata2.b.processi.senzaDelega.titolo": "Ti serve la delega dei Processi",
  "ondata2.b.processi.senzaDelega.testo": "I processi li vede e li modifica chi ha la delega dell'area Processi, o di un singolo processo. Chiedila a {nomi}: la assegna in Configurazione → Persone → Responsabili.",
  "ondata2.b.chi.amministratore": "chi amministra l'organizzazione",

  // 5-6. Test: ruoli che servono e piano fatto di cartelle
  "ondata2.b.test.piano.cartelle": "Non c'è un «Nuovo piano»: il piano sono le cartelle. Crea una cartella per ogni piano (per esempio una per rilascio o per applicazione) e mettici i casi.",
  "ondata2.b.test.piano.soloLettura": "Qui puoi solo consultare: per creare casi e cartelle serve il ruolo «Responsabile dei test»; per eseguire i test, nei Cicli, il ruolo «Tester».",
  "ondata2.b.test.piano.soloScrittura": "Per creare casi e cartelle serve il ruolo «Responsabile dei test». I test si eseguono nei Cicli.",
  "ondata2.b.test.cicli.soloLettura": "Qui puoi solo consultare: per eseguire i test serve il ruolo «Tester», per creare un ciclo il ruolo «Responsabile dei test».",
  "ondata2.b.test.cicli.soloNuovo": "Per creare un ciclo serve il ruolo «Responsabile dei test».",
  "ondata2.b.test.concede": "I ruoli li concede {nomi}.",

  // 7. Dipendenze: applicazioni separate dagli oggetti di lavoro
  "ondata2.b.dip.architettura": "Fra applicazioni e asset",
  "ondata2.b.dip.lavoro": "Fra oggetti di lavoro",
  "ondata2.b.dip.lavoroAiuto": "Work package, impatti e altri elementi che dipendono l'uno dall'altro: non sono applicazioni, anche quando il titolo ne ripete il nome.",
  "ondata2.b.dip.di": "{type} di {parent}",

  // 9. Continuità nella scheda dell'applicazione
  "ondata2.b.cont.capability": "Capability servite e la loro BIA",
  "ondata2.b.cont.nessunaCapability": "L'applicazione non supporta ancora nessuna capability: senza, nessuna BIA le chiede RTO e RPO.",
  "ondata2.b.cont.collega": "Collega le capability",
  "ondata2.b.cont.senzaBia": "Nessuna BIA",
  "ondata2.b.cont.apri": "Apri",
  "ondata2.b.cont.avvia": "Avvia la BIA",
  "ondata2.b.cont.avviaAria": "Avvia la BIA di {name}",
  "ondata2.b.cont.chiAvvia": "La BIA la avvia chi ha il ruolo «Responsabile della continuità».",

  // 10. Titolare della BIA
  "ondata2.b.bia.titolare": "Titolare",
  "ondata2.b.bia.nessunTitolare": "nessuno",

  // 11-13. Documenti
  "ondata2.b.doc.bozza.titolo": "Bozza · non controllato",
  "ondata2.b.doc.bozza.testo": "Chi può scrivere lo modifica quando vuole e non ha una versione approvata. Se è una procedura o una politica, rendilo controllato: passa da revisione e approvazione e chi legge vede sempre la versione in vigore.",
  "ondata2.b.doc.bozza.azione": "Rendilo controllato",
  "ondata2.b.doc.control.servono": "Scegli almeno un revisore e un approvatore: senza, «Invia in revisione» resta bloccato.",
  "ondata2.b.doc.nuovo": "Nuovo documento",
  "ondata2.b.doc.spazio": "Spazio",

  // 14. «+ Crea»
  "ondata2.b.crea.kind.risk_report": "Segnala un rischio",
  "ondata2.b.crea.kind.application": "Applicazione",
  "ondata2.b.crea.kind.test_case": "Caso di test",
  "ondata2.b.crea.segnala.testo": "La segnalazione chiede descrizione, categoria, valutazione e cosa è esposto: si compila nel modulo dei Rischi.",
  "ondata2.b.crea.segnala.apri": "Apri il modulo della segnalazione",
  "ondata2.b.crea.spazioTest": "Spazio dei test",
} satisfies Source;
