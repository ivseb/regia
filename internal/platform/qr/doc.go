// Package qr è un piccolo encoder di codici QR (ISO/IEC 18004) per l'attivazione del
// TOTP: modalità byte, correzione d'errore M, versioni da 1 a 15 (fino a 412 byte),
// scelta della maschera con le penalità dello standard. Niente servizi esterni: il QR
// del segreto non deve mai lasciare il server.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package qr
