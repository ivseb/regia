// Testi dei significati di fase (internal/engine/meaning.go): nome e spiegazione, per chiave.
import type { Key } from "../../i18n/core";

export const MEANING_NAME: Record<string, Key> = {
  bozza: "settings.significato.bozza",
  inviata: "settings.significato.inviata",
  presa_in_carico: "settings.significato.presa_in_carico",
  valutazione: "settings.significato.valutazione",
  priorita: "settings.significato.priorita",
  approvazione: "settings.significato.approvazione",
  approvata: "settings.significato.approvata",
  esecuzione: "settings.significato.esecuzione",
  pianificazione: "settings.significato.pianificazione",
  chiusura: "settings.significato.chiusura",
  accettata: "settings.significato.accettata",
};

export const MEANING_HELP: Record<string, Key> = {
  bozza: "settings.significato.bozza.aiuto",
  inviata: "settings.significato.inviata.aiuto",
  presa_in_carico: "settings.significato.presa_in_carico.aiuto",
  valutazione: "settings.significato.valutazione.aiuto",
  priorita: "settings.significato.priorita.aiuto",
  approvazione: "settings.significato.approvazione.aiuto",
  approvata: "settings.significato.approvata.aiuto",
  esecuzione: "settings.significato.esecuzione.aiuto",
  pianificazione: "settings.significato.pianificazione.aiuto",
  chiusura: "settings.significato.chiusura.aiuto",
  accettata: "settings.significato.accettata.aiuto",
};
