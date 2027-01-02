package config

import "time"

// Workers separa la frequenza dei controlli dai termini fissati da ogni organizzazione.
type Workers struct {
	Enabled          bool          `env:"REGIA_WORKERS" default:"true" area:"Lavori periodici" desc:"Avvia i lavori periodici di questa replica. Con off non ne avvia nessuno."`
	Webhook          time.Duration `env:"REGIA_WEBHOOK_INTERVAL" default:"5s" area:"Lavori periodici" desc:"Consegna dei webhook. Zero disattiva il lavoro."`
	GitHub           time.Duration `env:"REGIA_GITHUB_INTERVAL" default:"1m" area:"Lavori periodici" desc:"Sincronizzazione GitHub. Zero disattiva il lavoro."`
	GitLab           time.Duration `env:"REGIA_GITLAB_INTERVAL" default:"1m" area:"Lavori periodici" desc:"Sincronizzazione GitLab. Zero disattiva il lavoro."`
	Gitea            time.Duration `env:"REGIA_GITEA_INTERVAL" default:"1m" area:"Lavori periodici" desc:"Sincronizzazione Gitea. Zero disattiva il lavoro."`
	ServiceNow       time.Duration `env:"REGIA_SERVICENOW_INTERVAL" default:"1m" area:"Lavori periodici" desc:"Sincronizzazione ServiceNow. Zero disattiva il lavoro."`
	ALM              time.Duration `env:"REGIA_ALM_INTERVAL" default:"1m" area:"Lavori periodici" desc:"Sincronizzazione ALM. Zero disattiva il lavoro."`
	Sonar            time.Duration `env:"REGIA_SONAR_INTERVAL" default:"1m" area:"Lavori periodici" desc:"Sincronizzazione SonarQube. Zero disattiva il lavoro."`
	AIRetention      time.Duration `env:"REGIA_AI_RETENTION_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Pulizia delle conversazioni AI. Zero disattiva il lavoro."`
	Wiki             time.Duration `env:"REGIA_WIKI_INTERVAL" default:"5m" area:"Lavori periodici" desc:"Aggiornamento delle wiki personali. Zero disattiva il lavoro."`
	Discovery        time.Duration `env:"REGIA_DISCOVERY_INTERVAL" default:"30s" area:"Lavori periodici" desc:"Lettura del materiale delle Discovery. Zero disattiva il lavoro."`
	GRC              time.Duration `env:"REGIA_GRC_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Ricalcolo dell’applicabilità dei controlli. Zero disattiva il lavoro."`
	DORA             time.Duration `env:"REGIA_DORA_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Ricalcolo delle metriche DORA. Zero disattiva il lavoro."`
	SecurityCadence  time.Duration `env:"REGIA_SECURITY_CADENCE_INTERVAL" default:"24h" area:"Lavori periodici" desc:"Scadenze dei test di sicurezza. Zero disattiva il lavoro."`
	ReviewSLA        time.Duration `env:"REGIA_REVIEW_SLA_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Scadenze delle valutazioni. Zero disattiva il lavoro."`
	Approval         time.Duration `env:"REGIA_APPROVAL_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Solleciti delle approvazioni e apertura dei cancelli di fase che non chiedono firme. Zero disattiva il lavoro."`
	TestingCondition time.Duration `env:"REGIA_TESTING_CONDITION_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Solleciti delle riserve di collaudo. Zero disattiva il lavoro."`
	Report           time.Duration `env:"REGIA_REPORT_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Promemoria dei report. Zero disattiva il lavoro."`
	DemandCampaign   time.Duration `env:"REGIA_DEMAND_CAMPAIGN_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Solleciti delle campagne di demand. Zero disattiva il lavoro."`
	Indicators       time.Duration `env:"REGIA_INDICATORS_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Calcolo degli indicatori. Zero disattiva il lavoro."`
	Process          time.Duration `env:"REGIA_PROCESS_INTERVAL" default:"1m" area:"Lavori periodici" desc:"Attivazione delle versioni dei processi. Zero disattiva il lavoro."`
	Requirement      time.Duration `env:"REGIA_REQUIREMENT_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Scadenze di requisiti e deroghe. Zero disattiva il lavoro."`
	Knowledge        time.Duration `env:"REGIA_KNOWLEDGE_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Promemoria dei documenti controllati. Zero disattiva il lavoro."`
	Access           time.Duration `env:"REGIA_ACCESS_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Revisione degli accessi. Zero disattiva il lavoro."`
	Reorg            time.Duration `env:"REGIA_REORG_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Riorganizzazioni programmate. Zero disattiva il lavoro."`
	Emergency        time.Duration `env:"REGIA_EMERGENCY_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Chiusura delle emergenze. Zero disattiva il lavoro."`
	Risk             time.Duration `env:"REGIA_RISK_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Scadenze dei rischi. Zero disattiva il lavoro."`
	Booking          time.Duration `env:"REGIA_BOOKING_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Solleciti degli esiti degli organi. Zero disattiva il lavoro."`
	Automation       time.Duration `env:"REGIA_AUTOMATION_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Automazioni dei processi. Zero disattiva il lavoro."`
	Vulnerability    time.Duration `env:"REGIA_VULNERABILITY_INTERVAL" default:"15m" area:"Lavori periodici" desc:"Scadenze delle vulnerabilità. Zero disattiva il lavoro."`
	PublicLists      time.Duration `env:"REGIA_PUBLIC_LISTS_INTERVAL" default:"5m" area:"Lavori periodici" desc:"Ogni quanto si guarda se gli elenchi pubblici dei problemi usati in attacchi vanno riletti (si rileggono ogni 6 ore, se un'organizzazione li usa). Zero disattiva il lavoro."`
	EarnedValue      time.Duration `env:"REGIA_EARNED_VALUE_INTERVAL" default:"24h" area:"Lavori periodici" desc:"Fotografie dell’earned value. Zero disattiva il lavoro."`
	SessionCleanup   time.Duration `env:"REGIA_SESSION_CLEANUP_INTERVAL" default:"1h" area:"Lavori periodici" desc:"Pulizia delle sessioni scadute. Zero disattiva il lavoro."`
}
