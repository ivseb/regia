package contract

// RepositoryRole distingue l'artefatto applicativo dalle risorse che lo supportano.
type RepositoryRole string

const (
	// ApplicationCode è il repository del codice di un'applicazione.
	ApplicationCode RepositoryRole = "application"
	// SharedLibrary è una libreria condivisa tra applicazioni.
	SharedLibrary RepositoryRole = "library"
	// Pipeline è il repository dei template e dei workflow di pipeline.
	Pipeline RepositoryRole = "pipeline"
	// Infrastructure è il repository dell'infrastruttura come codice.
	Infrastructure RepositoryRole = "infrastructure"
	// Documentation è il repository della documentazione.
	Documentation RepositoryRole = "documentation"
)

// Valid dice se il ruolo è uno dei cinque noti; il ruolo vuoto non lo è, anche se Application lo tratta come applicativo.
func (role RepositoryRole) Valid() bool {
	switch role {
	case ApplicationCode, SharedLibrary, Pipeline, Infrastructure, Documentation:
		return true
	}
	return false
}

// I servizi non gestiti da un connettore mantengono il comportamento originario.
func (role RepositoryRole) Application() bool { return role == "" || role == ApplicationCode }

// Versions dice se il repository ha versioni da seguire: applicazioni (anche col ruolo vuoto), librerie e infrastruttura; pipeline e documentazione no.
func (role RepositoryRole) Versions() bool {
	return role.Application() || role == SharedLibrary || role == Infrastructure
}
