// Package textextract estrae il testo semplice dai documenti allegati, perché l'assistente del
// GRC possa leggerli come dato: testo (txt, md, csv, json), documenti
// Word e OpenDocument (docx, odt: zip con XML) e PDF con testo. Solo libreria standard: niente
// OCR (un PDF scansionato non ha testo) e, per i PDF, un'estrazione semplice dei flussi di
// contenuto con le tabelle ToUnicode; un PDF cifrato o con caratteri senza tabella resta non
// letto. Tutto è limitato (byte letti, testo restituito) e nessun errore blocca il chiamante.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package textextract
