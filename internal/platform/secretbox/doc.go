// Package secretbox cifra i segreti a riposo (segreti TOTP, segreti dei webhook) con la
// chiave applicativa della cartella dati: AES-256-GCM, nonce casuale, e un "contesto"
// (per esempio l'id dell'account) legato al testo cifrato come dato autenticato, così un
// segreto copiato su un'altra riga non si decifra.
//
// Formato: 1 byte di versione (1) | 12 byte di nonce | testo cifrato con il tag.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package secretbox
