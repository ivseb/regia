package config

import (
	"fmt"
	"regia/internal/platform/config/env"
)

// Backup raccoglie le opzioni dei backup (variabili REGIA_BACKUP_*): cartella, backup prima di migrare, quanti conservarne e passphrase di cifratura.
type Backup struct {
	Dir           string `env:"REGIA_BACKUP_DIR" area:"Database" default:"<data>/backups" desc:"Cartella dei backup automatici e periodici."`
	BeforeMigrate bool   `env:"REGIA_BACKUP_BEFORE_MIGRATE" area:"Database" default:"true" desc:"Salva un backup prima di migrare un database già popolato."`
	Keep          int    `env:"REGIA_BACKUP_KEEP" area:"Database" default:"5" desc:"Numero di backup automatici da conservare. Con 0 li mantiene tutti."`
	Passphrase    string `env:"REGIA_BACKUP_PASSPHRASE" area:"Database" secret:"true" desc:"Passphrase di almeno 12 caratteri per cifrare i backup con age."`
}

// MinPassphrase è la lunghezza minima, in caratteri, della passphrase che cifra i backup.
const MinPassphrase = 12

// ReadPassphraseFile serve anche al flag esplicito di backup e ripristino.
func ReadPassphraseFile(path string) (string, error) {
	p, err := env.ReadSecret(path)
	if err != nil {
		return "", err
	}
	if len(p) < MinPassphrase {
		return "", fmt.Errorf("passphrase troppo corta: servono almeno %d caratteri", MinPassphrase)
	}
	return p, nil
}
