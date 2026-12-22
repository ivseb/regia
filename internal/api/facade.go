package api

import (
	"context"

	aihttp "regia/internal/api/ai"
	setuphttp "regia/internal/api/setup"
	"regia/internal/api/shared"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Options specifica i servizi e la configurazione usati da New.
type Options = shared.Options

// Problem è la risposta di errore HTTP di Regia.
type Problem = shared.Problem

// InitialSetup controlla il primo avvio di un’istanza vuota.
type InitialSetup = shared.InitialSetup

// OCR conserva le impostazioni del servizio di lettura dei documenti.
type OCR = aihttp.OCR

// Module descrive un modulo attivabile per organizzazione.
type Module = shared.Module

// Event è un aggiornamento inviato ai client in ascolto.
type Event = shared.Event

// MCPPath è il percorso del server MCP nel mux HTTP.
const MCPPath = shared.MCPPath

// LeanModelKey identifica il modello di Demand snello.
const LeanModelKey = setuphttp.LeanModelKey

// ModelResult descrive cosa è stato applicato all’organizzazione.
type ModelResult = setuphttp.ModelResult

// Provisioners restituisce le inizializzazioni disponibili alla creazione di un’organizzazione.
func Provisioners() []tenant.Provisioner { return setuphttp.Provisioners() }

// PrepareInitialSetup prepara il primo accesso solo quando manca un amministratore.
func PrepareInitialSetup(ctx context.Context, d *db.DB, dir string) (*InitialSetup, error) {
	return shared.PrepareInitialSetup(ctx, d, dir)
}

// NewOCR configura la lettura dei documenti per l’organizzazione indicata.
func NewOCR(endpoint, tenant, dir string) (*OCR, error) { return aihttp.NewOCR(endpoint, tenant, dir) }
