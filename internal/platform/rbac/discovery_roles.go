package rbac

// DiscoveryRoles sono i ruoli di sistema che valgono su una singola Discovery: lettura, redazione e
// pubblicazione. Non portano permessi (un incarico senza altro ambito varrebbe per l'organizzazione):
// il livello di accesso lo calcola discovery_access_of.
var DiscoveryRoles = []SystemRole{
	{"discovery_reader", "Lettore della Discovery", nil},
	{"discovery_editor", "Redattore della Discovery", nil},
	{"discovery_publisher", "Chi pubblica dalla Discovery", nil},
}
