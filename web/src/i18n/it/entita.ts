// Rischi e incidenti: entità del registro delle informazioni DORA (scheda «Entità del gruppo»,
// entità dei contratti, export per entità). Le chiavi iniziano con «entita.»: vedi GLOSSARIO.md.
import type { Source } from "../types";

export default {
  // Scheda «Entità del gruppo»
  "entita.tab": "Entità del gruppo",
  "entita.intro":
    "Il registro delle informazioni DORA dice chi lo tiene, quali entità finanziarie del gruppo sono nel perimetro e quali usano ciascun contratto con i fornitori ICT. Struttura ispirata ai modelli del registro: da verificare sul testo vigente.",
  "entita.new": "Nuova entità",
  "entita.none": "Nessuna entità nel registro. Comincia da quella che lo tiene.",
  "entita.col.lei": "LEI",
  "entita.col.name": "Entità",
  "entita.col.country": "Paese",
  "entita.col.authority": "Autorità competente",
  "entita.col.perimeter": "Perimetro",
  "entita.col.parent": "Entità madre",
  "entita.col.contracts": "Contratti usati",
  "entita.holder": "tiene il registro",
  "entita.in_scope": "nel perimetro",
  "entita.out_of_scope": "fuori perimetro",
  "entita.from": "dal {date}",
  "entita.until": "fino al {date}",
  "entita.edit": "Modifica",
  "entita.delete": "Cancella",
  "entita.delete_confirm":
    "Cancellare l'entità {name}? Si tolgono anche i collegamenti ai contratti. Se è uscita dal perimetro, meglio registrare la data di esclusione.",
  "entita.actions": "Azioni su {name}",

  // Modulo dell'entità
  "entita.form.title_new": "Nuova entità del registro",
  "entita.form.title_edit": "Modifica {name}",
  "entita.form.lei": "Codice LEI",
  "entita.form.lei_hint": "20 caratteri: 18 lettere maiuscole o cifre e 2 cifre di controllo.",
  "entita.form.name": "Nome",
  "entita.form.country": "Paese",
  "entita.form.type": "Tipo di entità finanziaria",
  "entita.form.authority": "Autorità competente",
  "entita.form.holder": "È l'entità che tiene il registro",
  "entita.form.parent_lei": "LEI dell'entità madre",
  "entita.form.parent_name": "Nome dell'entità madre",
  "entita.form.parent_hint": "Se la madre è nel registro basta il LEI: il nome si legge da lì.",
  "entita.form.included": "Inclusa nel perimetro dal",
  "entita.form.excluded": "Esclusa dal perimetro dal",
  "entita.form.notes": "Note",
  "entita.form.create": "Crea l'entità",
  "entita.form.save": "Salva",
  "entita.form.cancel": "Annulla",

  // Export
  "entita.export.title": "Export del registro per entità",
  "entita.export.list": "Elenco delle entità",
  "entita.export.uses": "Entità e contratti usati",
  "entita.export.hint":
    "Le colonne si scelgono nel registro delle informazioni, nella scheda dei fornitori ICT: lì ci sono anche le righe per entità.",
  "entita.grain.entity": "entità",
  "entita.grain.entity_contract": "entità e contratto",

  // Contratto
  "entita.contract.legend": "Entità che usano il contratto",
  "entita.contract.none_defined":
    "Nessuna entità nel registro: si aggiungono nella scheda «Entità del gruppo» di Rischi e incidenti.",
  "entita.contract.fact": "Usato da",
} satisfies Source;
