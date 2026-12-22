// Package setup serve «Inizia da qui» e il primo avvio: passi della messa in servizio, modelli applicati
// (/api/v1/setup/models, /applied), deleghe dei passi e chiusura. La configurazione iniziale (POST
// /api/v1/auth/setup) è aperta solo finché l'istanza è vuota; tutte le altre rotte richiedono
// tenant.admin (shared.Can). Le letture e le scritture sul database sono in internal/modules/setup.
package setup
