// Collegamenti aggiunti e tolti dalla scheda, documenti collegati e «a cui appartiene» di story, bug e task.
import type { Source } from "../types";

export default {
  "collegamenti.add": "Aggiungi",
  "collegamenti.type": "Tipo di collegamento",
  "collegamenti.target": "Elemento da collegare",
  "collegamenti.targetPlaceholder": "Cerca per chiave o titolo",
  "collegamenti.submit": "Collega",
  "collegamenti.cancel": "Annulla",
  "collegamenti.remove": "togli",
  "collegamenti.removeAria": "Togli il collegamento con {key}",
  "collegamenti.manage.sprint": "Si cambia dallo sprint",
  "collegamenti.manage.test": "Si cambia dal caso di test",
  "collegamenti.manage.risk": "Si cambia dal rischio o dall'incidente",
  "collegamenti.manage.dependencies": "Si cambia dalle dipendenze",
  "collegamenti.manage.architecture": "Si cambia dall'architettura",
  "collegamenti.manage.releases": "Si cambia dai rilasci",
  "collegamenti.docs.page": "Pagina da collegare",
  "collegamenti.docs.placeholder": "Cerca una pagina",
  "collegamenti.docs.removeAria": "Togli il documento {key}",
  "collegamenti.parent.epic": "Epica",
  "collegamenti.parent.story": "Story",
  "collegamenti.parent.any": "Appartiene a",
  "collegamenti.parent.none": "Nessuna",
} satisfies Source;
