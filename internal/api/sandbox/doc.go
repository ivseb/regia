// Package sandbox serve l'ambiente di prova sotto /api/v1/sandbox: creazione e ricreazione della copia, confronto per
// oggetto e promozione verso l'organizzazione principale. Lo stato si legge con una sessione normale;
// creare, ricreare, confrontare e promuovere richiedono tenant.admin (shared.Can). La logica sta in
// internal/modules/sandbox.
package sandbox
