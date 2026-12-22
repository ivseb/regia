// Package discovery serve Discovery sotto /api/v1/discovery: lo spazio che precede il demand, con fonti, note, vision,
// domande, analisi e candidati che una volta confermati diventano richieste o progetti. Richiede una
// sessione con organizzazione attiva; l'accesso a ogni spazio lo decide internal/modules/discovery. Le
// chiamate al modello passano da internal/ai.
package discovery
