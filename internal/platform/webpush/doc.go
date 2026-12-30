// Package webpush manda gli avvisi ai browser attraverso i servizi di chi li produce (RFC 8030, 8291 e 8292): firma la
// richiesta con la chiave dell'istanza e cifra il testo per il solo dispositivo che lo riceve.
//
// Non sa che cosa sia una notifica di Regia e non importa il nucleo, i moduli né internal/api.
package webpush
