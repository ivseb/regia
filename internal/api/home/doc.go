// Package home serve la pagina iniziale (/api/v1/home: le viste per attività e i riquadri di ciascuno) e i dati dei
// grafici personali (/api/v1/charts/data). Richiede una sessione con organizzazione attiva. Le viste vengono
// dai ruoli ma non concedono accessi: ogni riquadro legge con i permessi di chi guarda.
package home
