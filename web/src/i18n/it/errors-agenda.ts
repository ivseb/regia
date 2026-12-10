// Errori dell'agenda prenotabile degli organi (internal/modules/governance/booking.go e slots.go).
import type { Source } from "../types";

export default {
  "errors.validation.agenda.not_bookable": "Questo organo non ha un'agenda prenotabile: si attiva nelle impostazioni dell'organo.",
  "errors.validation.agenda.not_a_window": "Questa seduta non è una finestra prenotabile.",
  "errors.validation.agenda.window_closed": "La finestra è {status}: non si prenota più.",
  "errors.validation.agenda.window_past": "La finestra è già passata: scegli una data futura.",
  "errors.validation.agenda.window_exists": "C'è già una finestra a quella data e ora: scegli un altro giorno o un'altra ora.",
  "errors.validation.agenda.window_full": "La finestra è piena: ci stanno {capacity} iniziative.",
  "errors.validation.agenda.element_type": "Un elemento di tipo «{type}» non si prenota: servono un progetto, una richiesta o un work package.",
  "errors.validation.agenda.already_booked": "{key} è già prenotato: annulla la prenotazione che c'è prima di sceglierne un'altra.",
  "errors.validation.agenda.attachment_invalid": "Uno degli allegati scelti non è dell'iniziativa.",
  "errors.validation.agenda.booking_locked": "La prenotazione non si annulla più: la seduta si è già tenuta.",
  "errors.validation.agenda.promise_before": "La data promessa non può essere prima della seduta.",
  "errors.validation.agenda.promise_after": "L'esito si promette e si consegna a seduta svolta.",
  "errors.validation.agenda.already_delivered": "L'esito è già stato consegnato.",
  "errors.validation.agenda.time_invalid": "L'ora non è valida: scrivila come ore e minuti, per esempio 10:00.",
} satisfies Source;
