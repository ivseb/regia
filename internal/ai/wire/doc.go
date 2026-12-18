// Package wire raccoglie ciò che serve agli adattatori che parlano HTTP con il fornitore
// (OpenAI, Gemini, Ollama): richieste JSON, lettura degli eventi SSE e delle righe NDJSON,
// traduzione degli stati HTTP in ai.ProviderError senza riportare la risposta grezza (niente
// segreti nei log). Solo libreria standard.
//
// Non contiene logica di un fornitore in particolare: quella sta nell'adattatore del fornitore.
package wire
