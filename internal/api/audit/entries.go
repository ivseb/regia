package audit

import (
	"regia/internal/platform/audit"
)

// AuditEntry mantiene il formato del registro di audit nelle risposte HTTP senza duplicarne i campi.
type AuditEntry = audit.Entry
