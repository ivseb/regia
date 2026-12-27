// Selettori al posto dei codici digitati: collegamenti fatti
// scegliendo per nome invece di scrivere «DEM-12», «dora:Art. 9», «ARC-3» o «CHG0045120».
import type { Source } from "../types";

export default {
  "selectors.annulla": "Annulla",
  "selectors.change.richiesta": "Richiesta",
  "selectors.change.cerca": "Cerca la richiesta per titolo o chiave",
  "selectors.change.collega": "Collega",
  "selectors.change.detach": "Stacca dalla richiesta",
  "selectors.change.cambia": "Cambia richiesta",
  "selectors.change.open": "Collega a una richiesta",
  "selectors.change.nessuna": "Nessuna richiesta collegata al change.",
  "selectors.change.aiuto":
    "Lo fanno il demand manager, il PM o il PMO della richiesta. Rilasci, test e certificazione seguono il change.",
  "selectors.drop": "Togli",
  "selectors.add": "Aggiungi",
  "selectors.req.requisiti": "Requisiti",
  "selectors.req.cerca": "Cerca per articolo o titolo",
  "selectors.req.firstRegulation": "Scegli prima la normativa",
  "selectors.req.helpPartial":
    "Scegli la normativa, poi uno o più requisiti; segna «parziale» se il controllo ne copre solo una parte.",
  "selectors.regola.references": "Requisiti",
  "selectors.regola.tutti": "Tutti i requisiti della normativa",
  "selectors.raccolta.titolo": "Raccolte automatiche: da dove arrivano le evidenze",
  "selectors.raccolta.gate": "Decisioni dei gate di rilascio",
  "selectors.raccolta.certificazione": "Certificazioni dei rilasci",
  "selectors.raccolta.test": "Test dei change",
  "selectors.raccolta.continuita": "Prove di continuità operativa",
  "selectors.raccolta.logins": "Revisioni degli accessi",
  "selectors.evidenza.allegato": "allegato",
  "selectors.evidenza.file": "File da allegare",
  "selectors.evidenza.pagina": "Pagina della knowledge",
  "selectors.evidenza.searchPage": "Cerca la pagina per titolo",
  "selectors.evidenza.searchProcess": "Cerca il processo per nome",
  "selectors.evidenza.perimetro.application": "Applicazione",
  "selectors.evidenza.perimetro.process": "Processo",
  "selectors.evidenza.perimetro.legal_entity": "Entità legale",
  "selectors.rischio.exposed": "Applicazione, asset, fornitore, progetto, richiesta o controllo da collegare",
  "selectors.rischio.impacted": "Applicazione, asset o rischio da collegare",
  "selectors.ciclo.sconosciuto":
    "Regia non conosce un change con il numero {number}: i test entrano nella certificazione e nel gate solo quando la pipeline lo invia. Controlla che sia scritto bene.",
  "selectors.ciclo.vaBene": "Il numero è giusto",
  "selectors.seduta.cerca": "Cerca richiesta o progetto per titolo",
  "selectors.budget.elemento": "Richiesta o progetto",
  "selectors.budget.guida": "Budget della richiesta per l'esercizio {fy}: aggiungi le righe e mandalo in approvazione.",
  "selectors.budget.createAndSend": "Crea e invia in approvazione",
  "selectors.seduta.punto": "Richiesta o progetto da aggiungere",
} satisfies Source;
