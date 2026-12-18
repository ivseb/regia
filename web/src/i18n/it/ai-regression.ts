// Regressione per rischio nella pagina del ciclo di test (funzione «regressione», facoltativa).
// Le chiavi iniziano con «ai.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "ai.feature.regressione": "Regressione per rischio",
  "ai.feature.regressione.d":
    "Ordina e spiega in una riga i casi che Regia propone per la regressione di un ciclo di test. Senza AI la proposta c'è lo stesso.",
  "ai.regressione.title": "Regressione per rischio",
  "ai.regressione.propose": "Proponi la regressione",
  "ai.regressione.again": "Ricalcola",
  "ai.regressione.help":
    "Regia cerca i casi legati a ciò che cambia in questa versione: elementi con commit, file in comune con il lavoro passato, fallimenti recenti, bug aperti e applicazioni dipendenti. Niente si aggiunge finché non scegli.",
  "ai.regressione.helpAI":
    "Regia cerca i casi legati a ciò che cambia in questa versione: elementi con commit, file in comune con il lavoro passato, fallimenti recenti, bug aperti e applicazioni dipendenti; l'AI li ordina e spiega ciascuno. Niente si aggiunge finché non scegli.",
  "ai.regressione.noApplication":
    "Indica l'applicazione del ciclo per proporre la regressione: serve per sapere cosa è cambiato.",
  "ai.regressione.working": "Sto guardando cosa è cambiato e quali casi lo verificano…",
  "ai.regressione.nothing": "Nessun caso da proporre.",
  "ai.regressione.result": "{n} casi proposti.",
  "ai.regressione.basis":
    "Elementi cambiati: {changed}; file cambiati: {files}; applicazioni dipendenti: {dependents}.",
  "ai.regressione.window.release": "{service}: {n} commit nella finestra del rilascio con questa versione.",
  "ai.regressione.window.unreleased": "{service}: {n} commit dopo l'ultimo rilascio in produzione.",
  "ai.regressione.noServices": "Nessun servizio collegato all'applicazione: contano solo fallimenti, bug e dipendenze.",
  "ai.regressione.aiError": "L'AI non ha risposto: ordine e motivi sono quelli calcolati da Regia.",
  "ai.regressione.byAI": "Ordine e prima riga dall'AI; sotto, i motivi calcolati da Regia.",
  "ai.regressione.pickAll": "Seleziona tutti",
  "ai.regressione.pickNone": "Deseleziona tutti",
  "ai.regressione.pick": "Scegli {key} «{title}»",
  "ai.regressione.score": "rischio {n}",
  "ai.regressione.more": "(e altri {n})",
  "ai.regressione.reason.changed": "Verifica {ref} «{title}», cambiato in questa versione",
  "ai.regressione.reason.files": "Verifica lavoro che ha toccato file cambiati adesso: {path}",
  "ai.regressione.reason.failed": "Fallito o bloccato nell'ultima esecuzione ({date})",
  "ai.regressione.reason.bugs": "Verifica il bug aperto {ref} «{title}»",
  "ai.regressione.reason.dependent": "Applicazione dipendente: {title} ({via})",
  "ai.regressione.reason.application": "Caso dell'applicazione {title}",
  "ai.regressione.add": "Aggiungi al ciclo ({n})",
  "ai.regressione.discard": "Scarta",
  "ai.regressione.added": "Aggiunti al ciclo {n} casi: {keys}.",
  "ai.regressione.discarded": "{n} proposte scartate.",
  "ai.regressione.failed": "{key} non aggiunto: {error}",
} satisfies Source;
