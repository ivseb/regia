// Regressione per rischio nella pagina del ciclo di test (funzione «regression», facoltativa).
// Le chiavi iniziano con «ai.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "ai.feature.regression": "Regressione per rischio",
  "ai.feature.regression.d":
    "Ordina e spiega in una riga i casi che Regia propone per la regressione di un ciclo di test. Senza AI la proposta c'è lo stesso.",
  "ai.regression.title": "Regressione per rischio",
  "ai.regression.propose": "Proponi la regressione",
  "ai.regression.again": "Ricalcola",
  "ai.regression.help":
    "Regia cerca i casi legati a ciò che cambia in questa versione: elementi con commit, file in comune con il lavoro passato, fallimenti recenti, bug aperti e applicazioni dipendenti. Niente si aggiunge finché non scegli.",
  "ai.regression.helpAI":
    "Regia cerca i casi legati a ciò che cambia in questa versione: elementi con commit, file in comune con il lavoro passato, fallimenti recenti, bug aperti e applicazioni dipendenti; l'AI li ordina e spiega ciascuno. Niente si aggiunge finché non scegli.",
  "ai.regression.noApplication":
    "Indica l'applicazione del ciclo per proporre la regressione: serve per sapere cosa è cambiato.",
  "ai.regression.working": "Sto guardando cosa è cambiato e quali casi lo verificano…",
  "ai.regression.nothing": "Nessun caso da proporre.",
  "ai.regression.result": "{n} casi proposti.",
  "ai.regression.basis": "Elementi cambiati: {changed}; file cambiati: {files}; applicazioni dipendenti: {dependents}.",
  "ai.regression.window.release": "{service}: {n} commit nella finestra del rilascio con questa versione.",
  "ai.regression.window.unreleased": "{service}: {n} commit dopo l'ultimo rilascio in produzione.",
  "ai.regression.noServices": "Nessun servizio collegato all'applicazione: contano solo fallimenti, bug e dipendenze.",
  "ai.regression.aiError": "L'AI non ha risposto: ordine e motivi sono quelli calcolati da Regia.",
  "ai.regression.byAI": "Ordine e prima riga dall'AI; sotto, i motivi calcolati da Regia.",
  "ai.regression.pickAll": "Seleziona tutti",
  "ai.regression.pickNone": "Deseleziona tutti",
  "ai.regression.pick": "Scegli {key} «{title}»",
  "ai.regression.score": "rischio {n}",
  "ai.regression.more": "(e altri {n})",
  "ai.regression.reason.changed": "Verifica {ref} «{title}», cambiato in questa versione",
  "ai.regression.reason.files": "Verifica lavoro che ha toccato file cambiati adesso: {path}",
  "ai.regression.reason.failed": "Fallito o bloccato nell'ultima esecuzione ({date})",
  "ai.regression.reason.bugs": "Verifica il bug aperto {ref} «{title}»",
  "ai.regression.reason.dependent": "Applicazione dipendente: {title} ({via})",
  "ai.regression.reason.application": "Caso dell'applicazione {title}",
  "ai.regression.add": "Aggiungi al ciclo ({n})",
  "ai.regression.discard": "Scarta",
  "ai.regression.added": "Aggiunti al ciclo {n} casi: {keys}.",
  "ai.regression.discarded": "{n} proposte scartate.",
  "ai.regression.failed": "{key} non aggiunto: {error}",
} satisfies Source;
