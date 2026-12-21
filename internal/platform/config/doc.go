// Package config legge la configurazione da TOML, variabili d'ambiente e flag.
// Non c'è differenza tra SaaS e on-premise: cambiano solo i valori.
//
// Non contiene regole di dominio e non importa il nucleo, i moduli né internal/api.
package config

//go:generate go run ./internal/gendoc
