// Rischi e incidenti: entità del registro delle informazioni DORA (scheda «Entità del gruppo»,
// entità dei contratti, export per entità). Le chiavi iniziano con «entities.»: vedi GLOSSARIO.md.
import type { Source } from "../types";

export default {
  // Scheda «Entità del gruppo»
  "entities.tab": "Entità del gruppo",
  "entities.intro":
    "Il registro delle informazioni DORA dice chi lo tiene, quali entità finanziarie del gruppo sono nel perimetro e quali usano ciascun contratto con i fornitori ICT. Struttura ispirata ai modelli del registro: da verificare sul testo vigente.",
  "entities.new": "Nuova entità",
  "entities.none": "Nessuna entità nel registro. Comincia da quella che lo tiene.",
  "entities.col.lei": "LEI",
  "entities.col.name": "Entità",
  "entities.col.country": "Paese",
  "entities.col.authority": "Autorità competente",
  "entities.col.perimeter": "Perimetro",
  "entities.col.parent": "Entità madre",
  "entities.col.contracts": "Contratti usati",
  "entities.holder": "tiene il registro",
  "entities.in_scope": "nel perimetro",
  "entities.out_of_scope": "fuori perimetro",
  "entities.from": "dal {date}",
  "entities.until": "fino al {date}",
  "entities.edit": "Modifica",
  "entities.delete": "Cancella",
  "entities.delete_confirm":
    "Cancellare l'entità {name}? Si tolgono anche i collegamenti ai contratti. Se è uscita dal perimetro, meglio registrare la data di esclusione.",
  "entities.actions": "Azioni su {name}",

  // Modulo dell'entità
  "entities.form.title_new": "Nuova entità del registro",
  "entities.form.title_edit": "Modifica {name}",
  "entities.form.lei": "Codice LEI",
  "entities.form.lei_hint": "20 caratteri: 18 lettere maiuscole o cifre e 2 cifre di controllo.",
  "entities.form.name": "Nome",
  "entities.form.country": "Paese",
  "entities.form.type": "Tipo di entità finanziaria",
  "entities.form.authority": "Autorità competente",
  "entities.form.holder": "È l'entità che tiene il registro",
  "entities.form.parent_lei": "LEI dell'entità madre",
  "entities.form.parent_name": "Nome dell'entità madre",
  "entities.form.parent_hint": "Se la madre è nel registro basta il LEI: il nome si legge da lì.",
  "entities.form.included": "Inclusa nel perimetro dal",
  "entities.form.excluded": "Esclusa dal perimetro dal",
  "entities.form.notes": "Note",
  "entities.form.create": "Crea l'entità",
  "entities.form.save": "Salva",
  "entities.form.cancel": "Annulla",

  // Export
  "entities.export.title": "Export del registro per entità",
  "entities.export.list": "Elenco delle entità",
  "entities.export.uses": "Entità e contratti usati",
  "entities.export.hint":
    "Le colonne si scelgono nel registro delle informazioni, nella scheda dei fornitori ICT: lì ci sono anche le righe per entità.",
  "entities.grain.entity": "entità",
  "entities.grain.entity_contract": "entità e contratto",

  // Contratto
  "entities.contract.legend": "Entità che usano il contratto",
  "entities.contract.none_defined":
    "Nessuna entità nel registro: si aggiungono nella scheda «Entità del gruppo» di Rischi e incidenti.",
  "entities.contract.fact": "Usato da",
} satisfies Source;
