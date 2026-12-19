package contract

// RepositoryRole distingue l'artefatto applicativo dalle risorse che lo supportano.
type RepositoryRole string

const (
	ApplicationCode RepositoryRole = "application"
	SharedLibrary   RepositoryRole = "library"
	Pipeline        RepositoryRole = "pipeline"
	Infrastructure  RepositoryRole = "infrastructure"
	Documentation   RepositoryRole = "documentation"
)

func (role RepositoryRole) Valid() bool {
	switch role {
	case ApplicationCode, SharedLibrary, Pipeline, Infrastructure, Documentation:
		return true
	}
	return false
}

// I servizi non gestiti da un connettore mantengono il comportamento originario.
func (role RepositoryRole) Application() bool { return role == "" || role == ApplicationCode }

func (role RepositoryRole) Versions() bool {
	return role.Application() || role == SharedLibrary || role == Infrastructure
}
