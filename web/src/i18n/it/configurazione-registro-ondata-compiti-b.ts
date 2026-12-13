// Registro di audit: etichette delle azioni dei rilasci pianificati e degli elementi collegati a mano
// (verifica per compiti, tema «Rilasci»; devsecops/plans.go). Stanno in un configurazione-*.ts perché
// il test internal/platform/audit/etichette_test.go le cerca lì.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.responsibilities.rules": "Regole delle responsabilità aggiornate",
  "configurazione.audit.action.responsibilities.review": "Intervento amministrativo riesaminato",
  "configurazione.audit.action.responsibilities.tom": "Incarichi per programma e stream predisposti",
  "configurazione.audit.action.devsecops.release_plan.duty": "Responsabilità della finestra di rilascio aggiornata",

  "configurazione.audit.action.portfolio.value.plan": "Obiettivo di beneficio definito",
  "configurazione.audit.action.portfolio.value.measure": "Risultato dell’investimento registrato",
  "configurazione.audit.action.portfolio.value.decide": "Decisione sui benefici registrata",
  "configurazione.audit.action.devsecops.release_plan.freeze": "Perimetro del rilascio consolidato",
  "configurazione.audit.action.devsecops.release_plan.name": "Nome del rilascio aggiornato",
  "configurazione.audit.action.devsecops.release_item.confirm": "Inclusione nel rilascio confermata",

  "configurazione.audit.action.devsecops.asset_release.create": "Rilascio di un asset pianificato",
  "configurazione.audit.action.devsecops.asset_release.update": "Rilascio di un asset modificato",
  "configurazione.audit.action.devsecops.asset_release.cancel": "Rilascio di un asset annullato",
  "configurazione.audit.action.devsecops.release_plan.create": "Rilascio pianificato",
  "configurazione.audit.action.devsecops.release_plan.attach": "Rilascio pianificato agganciato a quello della pipeline",
  "configurazione.audit.action.devsecops.release_plan.cancel": "Rilascio pianificato annullato",
  "configurazione.audit.action.devsecops.release_item.add": "Elemento aggiunto a mano a un rilascio",
  "configurazione.audit.action.devsecops.release_item.remove": "Elemento tolto a mano da un rilascio",
  "configurazione.audit.action.devsecops.asset_release.change": "Change del rilascio di un asset cambiato",
} satisfies Source;
