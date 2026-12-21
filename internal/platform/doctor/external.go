package doctor

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/platform/db"
)

// External controlla separatamente le due identità. Il catalogo permette di verificare
// anche un database vuoto senza creare oggetti né provare una migrazione.
func External(ctx context.Context, r *Report, pools *db.DB) {
	var name string
	var fresh bool
	if err := pools.Owner.QueryRow(ctx, `select current_database(),to_regclass('public.elements') is null`).Scan(&name, &fresh); err != nil {
		r.add("piattaforma", Fail, "impossibile verificare il database di DATABASE_URL")
		return
	}
	checkAccess(ctx, r, pools.Owner, "piattaforma", ownerAccess)
	checkAccess(ctx, r, pools.Owner, "estensioni", extensions, fresh)
	checkAccess(ctx, r, pools.App, "applicazione", applicationAccess, name)
	if !fresh {
		checkAccess(ctx, r, pools.App, "funzioni", functions)
	}
}

// Le query restituiscono solo descrizioni fisse: gli errori di connessione possono contenere dati dell'URL.
func checkAccess(ctx context.Context, r *Report, pool *pgxpool.Pool, area, query string, args ...any) {
	rows, err := pool.Query(ctx, query, args...)
	if err == nil {
		var missing []string
		missing, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err == nil {
			if len(missing) == 0 {
				r.add(area, OK, "requisiti PostgreSQL soddisfatti")
			}
			for _, msg := range missing {
				r.add(area, Fail, "%s", msg)
			}
			return
		}
	}
	r.add(area, Fail, "controllo impossibile: verificare la connessione e i privilegi sul catalogo")
}

const ownerAccess = `select msg from pg_roles r cross join lateral (values
 ('serve BYPASSRLS per le operazioni tra organizzazioni',r.rolsuper or r.rolbypassrls),
 ('servono USAGE e CREATE sullo schema public',has_schema_privilege('public','USAGE') and has_schema_privilege('public','CREATE')),
 ('lo schema corrente deve essere public',current_schema()='public'),
 ('servono i linguaggi sql e plpgsql',has_language_privilege('sql','USAGE') and has_language_privilege('plpgsql','USAGE')),
 ('serve EXECUTE sui blocchi consultivi',has_function_privilege('pg_advisory_lock(bigint)','EXECUTE') and has_function_privilege('pg_advisory_unlock(bigint)','EXECUTE')),
 ('il ruolo deve possedere gli oggetti di Regia',not exists (
    select from pg_class c where c.relnamespace='public'::regnamespace
    and c.relname in ('schema_migrations','elements','tenants') and not pg_has_role(c.relowner,'USAGE'))),
 ('concedere SET ROLE mytrack_app al ruolo di piattaforma',not exists (select from pg_roles app where app.rolname='mytrack_app' and not pg_has_role(app.oid,'SET'))),
 ('creare prima il ruolo mytrack_app',exists (select from pg_roles where rolname='mytrack_app') or r.rolcreaterole or r.rolsuper)
) as checks(msg,ok) where r.rolname=current_user and ok is not true`

// La base commenta le estensioni anche quando esistono già: USAGE da solo non basta.
const extensions = `select required.name || case
 when e.oid is not null and e.extnamespace <> 'public'::regnamespace then ' deve essere nello schema public'
 when e.oid is not null then ' deve appartenere al ruolo che applica la base'
 else ' mancante: verificare disponibilità e permesso CREATE sul database' end
from (values ('pg_trgm'), ('pgcrypto'), ('unaccent')) required(name)
left join pg_extension e on e.extname=required.name
where case when e.oid is not null then
 e.extnamespace <> 'public'::regnamespace or ($1 and not pg_has_role(e.extowner,'USAGE'))
else not ($1 and has_database_privilege(current_database(),'CREATE') and exists (
 select from pg_available_extension_versions v join pg_available_extensions a
 on a.name=v.name and a.default_version=v.version where v.name=required.name
 and (v.trusted or not v.superuser or current_setting('is_superuser')='on'))) end`

const applicationAccess = `select msg from pg_roles r cross join lateral (values
 ('i due URL devono indicare lo stesso database',current_database()=$1),
 ('REGIA_APP_DATABASE_URL deve usare mytrack_app',current_user='mytrack_app'),
 ('mytrack_app non può essere superutente né avere BYPASSRLS',not r.rolsuper and not r.rolbypassrls),
 ('serve TEMPORARY sul database per i report',has_database_privilege(current_database(),'TEMPORARY')),
 ('serve USAGE sullo schema public',has_schema_privilege('public','USAGE') and current_schema()='public'),
 ('serve EXECUTE sui blocchi di transazione',has_function_privilege('pg_advisory_xact_lock(bigint)','EXECUTE'))
) as checks(msg,ok) where r.rolname=current_user and ok is not true`

const functions = `select 'serve EXECUTE su ' || signature from (values
 ('public.app_tenant()'), ('public.account_memberships(uuid)'), ('public.conf_viewer_ok(uuid)'),
 ('public.similarity(text,text)'), ('public.unaccent(text)'), ('public.digest(bytea,text)'),
 ('gen_random_uuid()'), ('set_config(text,text,boolean)')
) f(signature) where has_function_privilege(to_regprocedure(signature),'EXECUTE') is not true`
