// Package spa serve il frontend compilato: i file con l'impronta nel nome (assets/) si tengono in cache un anno,
// index.html mai, e ogni percorso che non è un file torna index.html per il routing lato client. Non
// conosce l'API né le sessioni.
package spa
