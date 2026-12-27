// Scritture del server che nessuna pagina chiama, con il motivo (prova: write-api.test.ts).
// Una riga in più qui è una cosa che a schermo non si può fare: si aggiunge solo sapendo perché.

const PIPELINE = "la chiama la pipeline o un sistema collegato, non una persona";
const SEDUTE = "a schermo le sedute si gestiscono dal calendario degli organi; il comando resta per gli script";
const AREE =
  "a schermo il budget si divide tutto insieme (PUT /budget/periods/*/areas); il comando singolo resta per gli script";
const APPROVA = "chi approva si decide in Configurazione, pagina «Chi approva»";

export const ECCEZIONI: Record<string, string> = {
  "POST /setup/models/*":
    "a schermo si sceglie come lavorare (POST /setup/start) e i modelli li combina il server; il modello singolo resta per script e riga di comando",
  "POST /governance/bodies/*/slots": SEDUTE,
  "POST /governance/slots/move": SEDUTE,
  "POST /governance/meetings/*/slot/cancel": SEDUTE,
  // Dati che arrivano da pipeline, scanner e sistemi collegati.
  "POST /devsecops/branches": PIPELINE,
  "POST /devsecops/check-runs": PIPELINE,
  "POST /devsecops/commits": PIPELINE,
  "POST /devsecops/dependency-updates": PIPELINE,
  "POST /devsecops/external-services": PIPELINE,
  "POST /devsecops/deployments": PIPELINE,
  "POST /devsecops/findings": PIPELINE,
  "POST /devsecops/fix-attempts": PIPELINE,
  "POST /devsecops/gate": PIPELINE,
  "POST /devsecops/lifecycles": PIPELINE,
  "POST /devsecops/ops/requests/*/status": PIPELINE,
  "POST /devsecops/pipeline-checks": PIPELINE,
  "POST /devsecops/releases": PIPELINE,
  "POST /devsecops/sboms": PIPELINE,
  "POST /devsecops/service-inventories": PIPELINE,
  "POST /devsecops/vuln-reports": PIPELINE,
  "POST /devsecops/gitea/webhook/*": PIPELINE,
  "POST /devsecops/github/webhook/*": PIPELINE,
  "POST /devsecops/gitlab/webhook/*": PIPELINE,
  "POST /devsecops/servicenow/webhook/*": PIPELINE,
  "POST /testing/junit": PIPELINE,
  "POST /grc/evidence/automatic": PIPELINE,

  // La stessa cosa si fa da un'altra parte.
  "POST /demand/requests/*/ev/snapshots":
    "la fotografia del mese si aggiorna da sola ogni giorno e a ogni modifica; il comando serve agli script per i mesi passati",
  "POST /budget/allocations": AREE,
  "PUT /budget/allocations/*/amount": AREE,
  "POST /budget/periods/*/root": AREE,
  "POST /budget/periods/*/open": AREE,
  "PUT /devsecops/gate/approvers": APPROVA,
  "PUT /devsecops/vuln/config/exception-policy": APPROVA,
  "PUT /requirement-config/exception-policy": APPROVA,
  "PUT /risk-config/acceptance-policy": APPROVA,
  "POST /org-units": "le unità si creano dall'albero dell'organizzazione (POST /org/units)",
  "PUT /types/*/locks/*/correction":
    "il pannello dell'elemento la manda con la versione del processo (PUT /processes/{key}/draft, changes.corrections)",
  "POST /security-tests/*/transitions":
    "i passaggi di fase li fa la testata della scheda (POST /elements/{id}/transitions)",
  "POST /problems/links":
    "deroghe, override e correzioni nascono già collegate; il lavoro che c'è si collega con /problems/work-links",
  "POST /budget/fiscal-years/*/periods": "i periodi nascono da soli con il plafond",
  "POST /governance/meetings/*/compose": "l'ordine del giorno si compone da solo aprendo la seduta",
  "POST /projects/document-plan/import":
    "stessa cosa di PUT /projects/document-plan, che la pagina usa anche per importare",
  "POST /devsecops/gitea/integrations/*/repos/accept": "secondo nome di …/repositories/accept, usato dalla pagina",
  "PUT /devsecops/gitea/integrations/*/repos/*": "secondo nome di …/repositories/{repo}, usato dalla pagina",

  // Strumenti per chi installa Regia.
  "POST /ai/backtest/impacts": "prova di qualità delle proposte AI, per chi amministra l'istanza",
  "POST /grc/import": "pacchetto di conformità da un'altra istanza, con la chiave API",
  "POST /grc/mappings/import": "corrispondenze fra norme da un'altra istanza, con la chiave API",
  "POST /requirement-config/import": "cataloghi dei requisiti da un'altra istanza, con la chiave API",
  "POST /review-config/import": "questionari da un'altra istanza, con la chiave API",
  "POST /security-tests/setup": "prepara i test di sicurezza la prima volta: lo fa l'avvio dell'istanza",
  "POST /supplier-portal/ops/requests": "richieste del fornitore con la sua chiave API",

  // Da fare: il server lo permette e a schermo non c'è ancora (verifica di modificabilità, righe medie e basse).
  "PUT /change-blackouts/*": "da fare: correggere un periodo di blocco dei change (oggi si toglie e si rifà)",
  "DELETE /finance/import-profiles/*": "da fare: eliminare un profilo di importazione dei costi",
  "DELETE /import-profiles/*": "da fare: eliminare un profilo di importazione delle attività",
  "PATCH /processes/*/guides/*": "da fare: correggere una guida del processo (oggi si toglie e si rifà)",
};
