// Collegamenti aggiunti e tolti dalla scheda, documenti collegati e «a cui appartiene» di story, bug e task.
import type { Source } from "../types";

export default {
  "links.add": "Aggiungi",
  "links.type": "Tipo di collegamento",
  "links.target": "Elemento da collegare",
  "links.targetPlaceholder": "Cerca per chiave o titolo",
  "links.submit": "Collega",
  "links.cancel": "Annulla",
  "links.remove": "togli",
  "links.removeAria": "Togli il collegamento con {key}",
  "links.manage.sprint": "Si cambia dallo sprint",
  "links.manage.test": "Si cambia dal caso di test",
  "links.manage.risk": "Si cambia dal rischio o dall'incidente",
  "links.manage.dependencies": "Si cambia dalle dipendenze",
  "links.manage.architecture": "Si cambia dall'architettura",
  "links.manage.releases": "Si cambia dai rilasci",
  "links.docs.page": "Pagina da collegare",
  "links.docs.placeholder": "Cerca una pagina",
  "links.docs.removeAria": "Togli il documento {key}",
  "links.parent.epic": "Epica",
  "links.parent.story": "Story",
  "links.parent.any": "Appartiene a",
  "links.parent.none": "Nessuna",
} satisfies Source;
