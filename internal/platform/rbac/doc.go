// Package rbac definisce i permessi e i ruoli di sistema creati con ogni tenant.
// I ruoli sono dati (tabella roles): il tenant può crearne altri combinando i permessi.
//
// Non contiene il controllo dei permessi sulle richieste (sta in internal/api) né regole di
// dominio dei moduli.
package rbac
