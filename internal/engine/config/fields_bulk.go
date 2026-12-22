package config

// IsUUID dice se il testo è un id (minuscolo) di un elemento, un'opzione o un membro.
func IsUUID(s string) bool { return UuidRe.MatchString(s) }
