package requirements

// Dati scritti nella storia degli elementi, nel registro e negli avvisi. Le chiavi sono quelle che
// l'interfaccia e i report leggono: i nomi dei campi JSON non si cambiano.

// stakeholderActivity: un ruolo dato a una persona o a un gruppo.
type stakeholderActivity struct {
	MemberID string `json:"member_id"`
	GroupID  string `json:"group_id"`
}

// unitStakeholderActivity: un ruolo dato a un'unità.
type unitStakeholderActivity struct {
	UnitID string `json:"unit_id"`
}

// requirementsCreatedActivity: i requisiti nati da una valutazione.
type requirementsCreatedActivity struct {
	Requirements []string `json:"requirements"`
}

// requirementCreatedActivity: un requisito nato sulla richiesta, sul progetto o sull'impatto.
type requirementCreatedActivity struct {
	Requirement string `json:"requirement"`
	Title       string `json:"title"`
	Origin      string `json:"origin"`
	Scope       string `json:"scope"`
}

// catalogOrigin sono i dati della voce di catalogo da cui nasce un requisito.
type catalogOrigin struct {
	Catalog        string `json:"catalog"`
	CatalogVersion int    `json:"catalog_version"`
	Item           string `json:"item"`
	Baseline       string `json:"baseline"`
}

// prescriptionOrigin sono i dati della prescrizione da cui nasce un requisito.
type prescriptionOrigin struct {
	Prescription string `json:"prescription"`
	Review       string `json:"review"`
}

// requirementCreateAudit: la creazione di un requisito nel registro. Progetto, prescrizione e catalogo ci sono
// solo quando il requisito nasce da lì.
type requirementCreateAudit struct {
	Origin  string `json:"origin"`
	Scope   string `json:"scope"`
	Request string `json:"request"`
	Project string `json:"project,omitempty"`
	*prescriptionOrigin
	*catalogOrigin
}

// requirementAssignedNotice: l'avviso a chi realizza un requisito appena creato.
type requirementAssignedNotice struct {
	Event  string `json:"event"`
	Origin string `json:"origin"`
}

// criterionActivity: il criterio di verifica cambiato.
type criterionActivity struct {
	Category  string `json:"category"`
	Method    string `json:"method"`
	Criterion string `json:"criterion"`
}

// requirementUpdateAudit: la modifica del criterio nel registro.
type requirementUpdateAudit struct {
	Method       string `json:"method"`
	VerifierTeam string `json:"verifier_team"`
	VerifierRole string `json:"verifier_role"`
	Scope        string `json:"scope"`
}

// scopeActivity: l'ambito cambiato.
type scopeActivity struct {
	Scope string `json:"scope"`
}

// readyActivity: la cella segnata come realizzata.
type readyActivity struct {
	Impact string `json:"impact"`
	Note   string `json:"note"`
}

// readyAudit: la cella segnata come realizzata, nel registro.
type readyAudit struct {
	Impact string `json:"impact"`
}

// toVerifyNotice: l'avviso ai verificatori.
type toVerifyNotice struct {
	Event       string `json:"event"`
	Impact      string `json:"impact"`
	Application string `json:"application"`
}

// verifiedNotice: l'avviso a chi realizza, dopo una verifica manuale.
type verifiedNotice struct {
	Event  string `json:"event"`
	Impact string `json:"impact"`
}

// bulkNotice: l'avviso dopo un'azione in blocco, a chi verifica (bulk_ready) o a chi realizza (bulk_verified): uno
// solo, con il numero di requisiti.
type bulkNotice struct {
	Event string `json:"event"`
	Count int    `json:"count"`
}

// automaticVerifiedNotice: l'avviso a chi realizza, dopo una verifica automatica.
type automaticVerifiedNotice struct {
	Event  string `json:"event"`
	Method string `json:"method"`
}

// verificationActivity: la verifica firmata di una cella.
type verificationActivity struct {
	Impact      string `json:"impact"`
	Signature   string `json:"signature"`
	Links       int    `json:"links"`
	Attachments int    `json:"attachments"`
}

// automaticVerificationActivity: la verifica automatica da evidenza di una pipeline.
type automaticVerificationActivity struct {
	Impact    string `json:"impact"`
	Signature string `json:"signature"`
	Method    string `json:"method"`
	Check     string `json:"check"`
	Links     int    `json:"links"`
}

// verificationAudit: la verifica manuale nel registro.
type verificationAudit struct {
	Verification string   `json:"verification"`
	Impact       string   `json:"impact"`
	Outcome      string   `json:"outcome"`
	Signature    string   `json:"signature"`
	Attachments  []string `json:"attachments"`
	Evidence     string   `json:"evidence"`
}

// automaticVerificationAudit: la verifica automatica da evidenza nel registro.
type automaticVerificationAudit struct {
	Verification string `json:"verification"`
	Impact       string `json:"impact"`
	Outcome      string `json:"outcome"`
	Method       string `json:"method"`
	Collector    string `json:"collector"`
	Check        string `json:"check"`
	Evidence     string `json:"evidence"`
	Signature    string `json:"signature"`
}

// bulkAudit: un'azione in blocco nel registro.
type bulkAudit struct {
	Done    int    `json:"done"`
	Skipped int    `json:"skipped"`
	Note    string `json:"note"`
}

// bulkActivity: un'azione in blocco nella storia.
type bulkActivity struct {
	Done    int `json:"done"`
	Skipped int `json:"skipped"`
}

// bulkVerifiedPayload: la verifica in blocco dall'esito di un test, nel registro e nella storia.
type bulkVerifiedPayload struct {
	Test         string   `json:"test"`
	Verified     int      `json:"verified"`
	Rejected     int      `json:"rejected"`
	Skipped      int      `json:"skipped"`
	Requirements int      `json:"requirements"`
	Methods      []string `json:"methods"`
}

// bulkVerifyActivity: la verifica di un requisito dentro una verifica in blocco.
type bulkVerifyActivity struct {
	Test      string `json:"test"`
	Method    string `json:"method"`
	Collector string `json:"collector"`
}

// catalogKeyAudit: la bozza di un catalogo salvata o scartata.
type catalogKeyAudit struct {
	Key string `json:"key"`
}

// catalogPublishAudit: la pubblicazione di un catalogo.
type catalogPublishAudit struct {
	Key     string `json:"key"`
	Version int32  `json:"version"`
}

// baselineAudit: le baseline di un catalogo applicate a un elemento.
type baselineAudit struct {
	Catalog string `json:"catalog"`
	Created int    `json:"created"`
}

// settingsAudit: le impostazioni delle deroghe cambiate, con quelle di prima.
type settingsAudit struct {
	Levels     int       `json:"levels"`
	MaxDays    int       `json:"max_days"`
	NoticeDays int       `json:"notice_days"`
	OwnerFrom  string    `json:"owner_from"`
	Before     *Settings `json:"before"`
}

// policyAudit: la politica delle deroghe cambiata.
type policyAudit struct {
	Rules int `json:"rules"`
}

// releaseGateAudit: la decisione del gate di rilascio.
type releaseGateAudit struct {
	Allowed bool     `json:"allowed"`
	Request string   `json:"request"`
	Impacts []string `json:"impacts"`
	Missing int      `json:"missing"`
}

// configImportAudit: la configurazione dei requisiti importata.
type configImportAudit struct {
	Catalogs  []string `json:"catalogs"`
	Processes []string `json:"processes"`
	Settings  bool     `json:"settings"`
	Policy    bool     `json:"policy"`
}

// exceptionRequestedActivity: la deroga chiesta (o il suo rinnovo).
type exceptionRequestedActivity struct {
	Exception string `json:"exception"`
	Risk      string `json:"risk"`
	ExpiresOn string `json:"expires_on"`
	Renewal   int    `json:"renewal"`
}

// exceptionRequestedAudit: la deroga chiesta nel registro.
type exceptionRequestedAudit struct {
	Requirement  string   `json:"requirement"`
	Impacts      []string `json:"impacts"`
	Risk         string   `json:"risk"`
	ExpiresOn    string   `json:"expires_on"`
	RenewalOf    string   `json:"renewal_of"`
	RenewalCount int      `json:"renewal_count"`
	Class        string   `json:"class"`
}

// exceptionUpdatedActivity: la deroga modificata.
type exceptionUpdatedActivity struct {
	Risk      string `json:"risk"`
	ExpiresOn string `json:"expires_on"`
}

// exceptionRenewedActivity: la deroga rinnovata da un'altra.
type exceptionRenewedActivity struct {
	Exception string `json:"exception"`
	ExpiresOn string `json:"expires_on"`
}

// exceptionStageAudit: il cambio di stadio di una deroga nel registro.
type exceptionStageAudit struct {
	Requirement string `json:"requirement"`
}

// exceptionNotice è l'avviso su una deroga (approvata, respinta, scaduta, revocata).
type exceptionNotice struct {
	Event       string `json:"event,omitempty"`
	Exception   string `json:"exception"`
	Requirement string `json:"requirement"`
}

// exceptionExpiringNotice è il preavviso di scadenza.
type exceptionExpiringNotice struct {
	Event       string `json:"event"`
	Exception   string `json:"exception"`
	Requirement string `json:"requirement"`
	ExpiresOn   string `json:"expires_on"`
	Days        int    `json:"days"`
}

// exceptionCan sono le azioni dell'attore sulla deroga.
type exceptionCan struct {
	Edit    bool `json:"edit"`
	ByAdmin bool `json:"by_admin"`
}
