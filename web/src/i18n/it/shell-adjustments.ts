// Ritocchi alla struttura comune: testi neutri senza la norma DORA, portale, filtri, team. Chiavi «shell.ritocchi.».
import type { Source } from "../types";

export default {
  "shell.tweaks.criticalFunction": "Supporta una funzione essenziale o importante",
  "shell.tweaks.criticalSupplier": "Fornitore critico: {critical_reason}",
  "shell.tweaks.criticalFunctionDuration": "Funzione essenziale o importante: durata dello SLA",
  "shell.tweaks.addedToFactor": "Si somma al fattore della funzione essenziale: i due si moltiplicano.",
  "shell.tweaks.vulnExample":
    "su un'applicazione critica: {base} · con funzione essenziale: {dora} · funzione essenziale ed esposta: {both} · solo esposta: {exposed}",
  "shell.tweaks.cannotCreateRequests":
    "Non puoi creare richieste con il tuo ruolo. Se ti serve, chiedilo all'amministratore dell'organizzazione.",
  "shell.tweaks.portale.noteNeeded": "Per rinviare, respingere o mettere condizioni scrivi la nota.",
  "shell.tweaks.portale.viewOnly.title": "Il tuo ruolo non può aprire richieste",
  "shell.tweaks.portale.viewOnly.testo":
    "Con il ruolo di Lettore puoi guardare ma non aprire richieste dal portale. Per poterlo fare chiedi all'amministratore dell'organizzazione di cambiarti il ruolo. Se qualcuno ti ha chiesto di decidere su una richiesta, comparirà qui sotto, in «Da decidere»: se non la vedi, non c'è niente che aspetta te.",
  "shell.tweaks.portale.elsewhere.title": "Apri le richieste da «Nuova richiesta»",
  "shell.tweaks.portale.elsewhere.testo":
    "Il portale serve a chi non lavora in Regia ogni giorno. Tu apri le richieste da Demand e le segui da lì. Se qualcuno ti ha chiesto di decidere su una richiesta, compare qui sotto, in «Da decidere».",
  "shell.tweaks.team.onlyContact": "solo il referente",
} satisfies Source;
