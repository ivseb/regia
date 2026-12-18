// Package contract è il contratto neutro tra Regia e le pipeline.
// Ogni sorgente (API di push, connettore GitHub/GitLab, profilo di template aziendali)
// traduce i propri dati in questi oggetti; il modulo devsecops li salva tramite Ingestor.
// Il contratto cresce solo per aggiunte: un campo nuovo è sempre facoltativo.
//
// Non contiene logica di un connettore né accesso al database: solo i tipi del contratto, che ogni
// sorgente compila e il modulo devsecops salva.
package contract
