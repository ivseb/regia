package config

import "time"

// Collab riguarda allegati ed email delle notifiche.
type Collab struct {
	MaxUploadMB  int           `env:"REGIA_MAX_UPLOAD_MB" area:"Avvio" default:"25" desc:"Dimensione massima di un allegato, da 1 a 4096 MiB."`
	SMTPHost     string        `env:"REGIA_SMTP_HOST" area:"Posta" required:"con SMTP" desc:"Nome del server SMTP, senza porta."`
	SMTPPort     int           `env:"REGIA_SMTP_PORT" area:"Posta" default:"587" desc:"Porta SMTP. La porta 465 usa TLS implicito."`
	SMTPUser     string        `env:"REGIA_SMTP_USER" area:"Posta" desc:"Nome utente per l’autenticazione SMTP."`
	SMTPPassword string        `env:"REGIA_SMTP_PASSWORD" area:"Posta" secret:"true" desc:"Password SMTP, trasmessa solo su connessione cifrata."`
	SMTPFrom     string        `env:"REGIA_SMTP_FROM" area:"Posta" required:"con SMTP" desc:"Mittente delle notifiche e degli inviti."`
	MailInterval time.Duration `env:"REGIA_MAIL_INTERVAL" area:"Lavori periodici" default:"3m" desc:"Finestra di raggruppamento delle notifiche email, almeno 10s. Zero disattiva l’invio periodico."`
	PushInterval time.Duration `env:"REGIA_PUSH_INTERVAL" area:"Lavori periodici" default:"5s" desc:"Consegna degli avvisi ai browser delle persone, dove l’organizzazione l’ha accesa. Zero disattiva il lavoro."`
	BaseURL      string        `env:"REGIA_BASE_URL" area:"Avvio" desc:"URL pubblico per i collegamenti nelle email e nei webhook."`
}
