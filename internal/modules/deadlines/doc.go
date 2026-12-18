// Package deadlines tiene insieme ciò che deroghe ai requisiti, eccezioni sulle vulnerabilità e piani di rimedio
// hanno in comune: le classi (durata massima, rinnovi ammessi, preavviso) e la coda unica delle scadenze, con un
// registro di sorgenti a cui ogni modulo può aggiungere le sue.
//
// Non contiene dettagli HTTP e non importa internal/api: instradamento, permessi e risposte stanno
// in internal/api.
package deadlines
