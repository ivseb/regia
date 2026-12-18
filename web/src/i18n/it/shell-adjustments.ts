// Ritocchi alla struttura comune: testi neutri senza la norma DORA, portale, filtri, team. Chiavi «shell.ritocchi.».
import type { Source } from "../types";

export default {
  "shell.ritocchi.funzioneCritica": "Supporta una funzione essenziale o importante",
  "shell.ritocchi.fornitoreCritico": "Fornitore critico: {critical_reason}",
  "shell.ritocchi.funzioneCriticaDurata": "Funzione essenziale o importante: durata dello SLA",
  "shell.ritocchi.siSommaAlFattore": "Si somma al fattore della funzione essenziale: i due si moltiplicano.",
  "shell.ritocchi.vulnExample":
    "su un'applicazione critica: {base} · con funzione essenziale: {dora} · funzione essenziale ed esposta: {both} · solo esposta: {exposed}",
  "shell.ritocchi.nonPuoiCreareRichieste":
    "Non puoi creare richieste con il tuo ruolo. Se ti serve, chiedilo all'amministratore dell'organizzazione.",
  "shell.ritocchi.portale.serveNota": "Per rinviare, respingere o mettere condizioni scrivi la nota.",
  "shell.ritocchi.portale.soloLettura.title": "Il tuo ruolo non può aprire richieste",
  "shell.ritocchi.portale.soloLettura.testo":
    "Con il ruolo di Lettore puoi guardare ma non aprire richieste dal portale. Per poterlo fare chiedi all'amministratore dell'organizzazione di cambiarti il ruolo. Se qualcuno ti ha chiesto di decidere su una richiesta, comparirà qui sotto, in «Da decidere»: se non la vedi, non c'è niente che aspetta te.",
  "shell.ritocchi.team.soloReferente": "solo il referente",
} satisfies Source;
