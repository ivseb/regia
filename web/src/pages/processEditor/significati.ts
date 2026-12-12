// Testi dei significati di fase (internal/engine/significato.go): nome e spiegazione, per chiave.
import type { Key } from "../../i18n/core";

export const MEANING_NAME: Record<string, Key> = {
  bozza: "configurazione.significato.bozza",
  inviata: "configurazione.significato.inviata",
  presa_in_carico: "configurazione.significato.presa_in_carico",
  valutazione: "configurazione.significato.valutazione",
  priorita: "configurazione.significato.priorita",
  approvazione: "configurazione.significato.approvazione",
  approvata: "configurazione.significato.approvata",
  esecuzione: "configurazione.significato.esecuzione",
  pianificazione: "configurazione.significato.pianificazione",
  chiusura: "configurazione.significato.chiusura",
  accettata: "configurazione.significato.accettata",
};

export const MEANING_HELP: Record<string, Key> = {
  bozza: "configurazione.significato.bozza.aiuto",
  inviata: "configurazione.significato.inviata.aiuto",
  presa_in_carico: "configurazione.significato.presa_in_carico.aiuto",
  valutazione: "configurazione.significato.valutazione.aiuto",
  priorita: "configurazione.significato.priorita.aiuto",
  approvazione: "configurazione.significato.approvazione.aiuto",
  approvata: "configurazione.significato.approvata.aiuto",
  esecuzione: "configurazione.significato.esecuzione.aiuto",
  pianificazione: "configurazione.significato.pianificazione.aiuto",
  chiusura: "configurazione.significato.chiusura.aiuto",
  accettata: "configurazione.significato.accettata.aiuto",
};
