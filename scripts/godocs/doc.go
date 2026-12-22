// Command godocs genera la documentazione navigabile dei pacchetti Go del repository.
//
// Legge solo i sorgenti (go/parser e go/doc, senza compilare) e scrive HTML statico, senza
// JavaScript né risorse esterne, in una cartella: un indice dei pacchetti raggruppati per strato
// e una pagina per pacchetto. Non si usa pkgsite perché il modulo si chiama «regia», senza dominio,
// e pkgsite scambia i suoi percorsi per libreria standard.
//
// Uso, dalla radice del repository:
//
//	go run ./scripts/godocs [-root .] [-out bin/docs]
//
// I pacchetti generati da sqlc compaiono nell'indice con una riga e senza pagina: sono migliaia di
// funzioni che nessuno legge.
package main
