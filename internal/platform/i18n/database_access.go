package i18n

func init() {
	Register(map[string]Msg{
		"database.access.unavailable": {It: "Impossibile verificare i privilegi del ruolo applicativo.", En: "Unable to check application role privileges."},
		"database.access.role":        {It: "Il ruolo applicativo non può essere superutente o avere BYPASSRLS.", En: "The application role must be neither a superuser nor granted BYPASSRLS."},
		"database.access.partition":   {It: "Il ruolo applicativo ha privilegi diretti su una partizione figlia.", En: "The application role has direct privileges on a child partition."},
		"database.access.rls":         {It: "Il ruolo applicativo accede a una tabella con tenant_id senza RLS attiva.", En: "The application role can access a table with tenant_id without active RLS."},
		"database.access.valid":       {It: "Ruolo applicativo, RLS e partizioni verificati.", En: "Application role, RLS and partitions verified."},
	})
}
