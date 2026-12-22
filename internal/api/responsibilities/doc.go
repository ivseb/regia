// Package responsibilities serve la pagina «Responsabilità» e «Chi fa cosa» (/api/v1/who-can, /api/v1/grantors,
// /api/v1/admin/responsibilities, /api/v1/admin/who-does-what): regole di governo, riesami in sospeso
// dell'amministratore e chi può concedere un permesso. Le rotte amministrative passano da
// shared.AdminOnly; la lettura delle persone che possono fare una cosa richiede la lettura degli
// elementi. La logica è in internal/modules/responsibilities.
package responsibilities
