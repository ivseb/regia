// Errori del lavoro gestibile dalla scheda (scadenza, etichette, spostamento, cambio di tipo, chi segue).
import type { Source } from "../types";

export default {
  "errors.validation.work.label_exists": "Esiste già un'etichetta «{name}».",
  "errors.validation.work.move_same_space": "È già nello spazio {space}.",
  "errors.validation.work.move_not_team_space": "Lo spazio di arrivo non è quello di un team.",
  "errors.validation.work.move_type_not_admitted": "Il team di {space} non lavora con questi tipi: {types}.",
  "errors.validation.work.change_type_parent": "Come {type} non può stare sotto {parent}: staccalo prima o scegli un altro tipo.",
  "errors.validation.work.change_type_children": "Come {type} non può avere i figli che ha: spostali o eliminali prima.",
  "errors.validation.work.change_type_key": "La chiave di un {type} è diversa: il tipo non si cambia da qui.",
  "errors.validation.work.change_type_same": "È già di tipo {type}.",
  "errors.validation.work.no_matching_phase": "Il processo di destinazione non ha una fase come «{phase}»: portalo prima in un'altra fase.",
  "errors.validation.watcher_cannot_read": "Questa persona non può leggere l'elemento: non lo vedrebbe.",
  "errors.validation.testing.run_imported": "L'esecuzione è stata importata: i bug restano dove sono.",
  "errors.validation.testing.not_a_bug": "Questo elemento non è un bug.",
  "errors.validation.testing.step_no_bug": "Il passo non ha un bug collegato.",
} satisfies Source;
