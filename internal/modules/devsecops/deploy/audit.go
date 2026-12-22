package deploy

// Payload del registro per servizi, ambienti, change, rilasci e deploy: i nomi delle chiavi
// sono quelli letti dalla storia e dai cataloghi, non si cambiano.

type serviceCreateAudit struct {
	Application string `json:"application"`
	Source      string `json:"source"`
}

type ServiceMapAudit struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Source string `json:"source"`
}

type ChangeCreateAudit struct {
	Number  string   `json:"number"`
	Aliases []string `json:"aliases"`
}

type ChangeRenumberAudit struct {
	Number   string `json:"number"`
	Previous string `json:"previous"`
	// Merged è assente quando l'unione non c'è stata (la rinumerazione a mano non unisce nulla).
	Merged *int `json:"merged,omitempty"`
}

type changeLinkAudit struct {
	Request string `json:"request"`
	By      string `json:"by"`
}

type checkRunAudit struct {
	Service string `json:"service"`
	Verdict string `json:"verdict"`
	Checks  int    `json:"checks"`
}

type ReleaseAudit struct {
	Service     string  `json:"service"`
	Environment *string `json:"environment"`
	Change      string  `json:"change"`
	Request     string  `json:"request"`
	Created     bool    `json:"created"`
	Checks      int     `json:"checks"`
}

type DeploymentAudit struct {
	Service     string  `json:"service"`
	Environment string  `json:"environment"`
	Status      string  `json:"status"`
	Change      *string `json:"change"`
}

type EnvironmentUpdateAudit struct {
	Production *bool    `json:"production"`
	Ordinal    *int     `json:"ordinal"`
	Kind       *string  `json:"kind"`
	Ignored    *bool    `json:"ignored"`
	Aliases    []string `json:"aliases"`
}

type serviceOwnerAudit struct {
	Owner string `json:"owner"`
}

type serviceNoteAudit struct {
	Note string `json:"note"`
}

type branchesAudit struct {
	DurableBranches []string `json:"durable_branches"`
	BranchDays      int      `json:"branch_days"`
}

type inventorySourceAudit struct {
	By     string `json:"by"`
	Source string `json:"source"`
}

type inventoryArchiveAudit struct {
	By     string `json:"by"`
	Source string `json:"source"`
	Note   string `json:"note"`
}

type inventoryApplicationAudit struct {
	By     string `json:"by"`
	Source string `json:"source"`
	Code   string `json:"code"`
	Origin string `json:"origin"`
}

type applicationJoinAudit struct {
	Into     string   `json:"into"`
	Services []string `json:"services"`
}

type applicationUnjoinAudit struct {
	By string `json:"by"`
}

type releaseWithdrawnAudit struct {
	Service string `json:"service"`
	Version string `json:"version"`
}

type ReleaseCandidateAudit struct {
	Service string  `json:"service"`
	Version string  `json:"version"`
	State   string  `json:"state"`
	Change  *string `json:"change"`
}

type deploymentWaitingAudit struct {
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Version     string `json:"version"`
}

type installationRetireAudit struct {
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Version     string `json:"version"`
	By          string `json:"by"`
}

// releaseActivityPayload è la riga della storia della richiesta quando un rilascio o un deploy
// ne tocca il change.
type releaseActivityPayload struct {
	Service     string `json:"service"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
	Change      string `json:"change"`
}
