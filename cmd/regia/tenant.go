package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang.org/x/term"

	"regia/internal/api"
	"regia/internal/modules/reviews"
	"regia/internal/platform/config"
	"regia/internal/platform/tenant"
)

func cmdTenant(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "provision" {
		return cmdTenantProvision(ctx, args[1:])
	}
	if len(args) > 0 && args[0] == "apply-model" {
		return cmdTenantApplyModel(ctx, args[1:])
	}
	if len(args) == 0 || args[0] != "create" {
		return errors.New("uso: regia tenant create --slug acme --name \"ACME S.p.A.\" --admin-email nome@dominio | regia tenant provision --slug acme | regia tenant apply-model --slug acme --model lean_demand|demand_project")
	}
	fs := flag.NewFlagSet("tenant create", flag.ContinueOnError)
	slug := fs.String("slug", "", "identificativo del tenant (minuscole, cifre, trattini)")
	name := fs.String("name", "", "nome dell'organizzazione")
	email := fs.String("admin-email", "", "email del primo amministratore")
	adminName := fs.String("admin-name", "", "nome visualizzato dell'amministratore")
	currency := fs.String("currency", "EUR", "valuta base (ISO 4217)")
	language := fs.String("language", "", "lingua del tenant e dei suoi dati di partenza: it o en (vuoto = italiano)")
	company := fs.Bool("company", true, "crea la società in cima all'albero: chi entra nell'organizzazione ne fa parte come Collaboratore")
	platformAdmin := fs.Bool("platform-admin", false, "rende superamministratore dell'istanza anche l'account dell'amministratore")
	cfg, err := config.Load(fs, args[1:])
	if err != nil {
		return err
	}
	log := newLogger(cfg)
	rt, err := start(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer rt.close()

	// La password non passa mai dalla riga di comando (finirebbe nella history):
	// variabile d'ambiente per gli script, altrimenti richiesta a terminale.
	pw := cfg.AdminPassword
	in := tenant.CreateInput{Slug: *slug, Name: *name, AdminEmail: *email, AdminName: *adminName, BaseCurrency: strings.ToUpper(*currency), Language: *language,
		Provision: api.Provisioners(), Company: *company}
	in.AdminPassword = pw
	out, err := tenant.Create(ctx, rt.db, in)
	if err != nil && pw == "" && strings.Contains(err.Error(), "serve una password") {
		if in.AdminPassword, err = askPassword(); err != nil {
			return err
		}
		out, err = tenant.Create(ctx, rt.db, in)
	}
	if err != nil {
		return err
	}
	if *platformAdmin {
		if err := tenant.SetPlatformAdmin(ctx, rt.db, *email, true); err != nil {
			return err
		}
		fmt.Printf("%s è ora superamministratore dell'istanza\n", *email)
	}
	fmt.Printf("Tenant creato: %s (%s)\n", *name, out.TenantID)
	if out.NewAccount {
		fmt.Printf("Nuovo account amministratore: %s\n", *email)
	} else {
		fmt.Printf("Account esistente aggiunto come amministratore: %s\n", *email)
	}
	return nil
}

func askPassword() (string, error) {
	fmt.Fprint(os.Stderr, "Password iniziale dell'amministratore (min. 12 caratteri): ")
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(b), err
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimRight(line, "\r\n"), err
}

func cmdTenantProvision(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("tenant provision", flag.ContinueOnError)
	slug := fs.String("slug", "", "identificativo del tenant")
	cfg, err := config.Load(fs, args)
	if err != nil {
		return err
	}
	rt, err := start(ctx, cfg, newLogger(cfg))
	if err != nil {
		return err
	}
	defer rt.close()
	// Senza la struttura di partenza: un aggiornamento non porta gruppi e uffici a chi non li ha scelti.
	if err := tenant.Provision(ctx, rt.db, *slug, api.BaseProvisioners()); err != nil {
		return err
	}
	fmt.Printf("Moduli configurati nel tenant %s\n", *slug)
	return nil
}

// cmdPlatformAdmin dà o toglie il ruolo di superamministratore dell'istanza: chi lo ha crea
// le organizzazioni dall'interfaccia (Organizzazioni). L'account deve già esistere.
func cmdPlatformAdmin(ctx context.Context, args []string) error {
	const uso = "uso: regia platform-admin grant|revoke --email nome@dominio"
	if len(args) == 0 || (args[0] != "grant" && args[0] != "revoke") {
		return errors.New(uso)
	}
	fs := flag.NewFlagSet("platform-admin", flag.ContinueOnError)
	email := fs.String("email", "", "email dell'account")
	cfg, err := config.Load(fs, args[1:])
	if err != nil {
		return err
	}
	if strings.TrimSpace(*email) == "" {
		return errors.New(uso)
	}
	rt, err := start(ctx, cfg, newLogger(cfg))
	if err != nil {
		return err
	}
	defer rt.close()
	on := args[0] == "grant"
	if err := tenant.SetPlatformAdmin(ctx, rt.db, *email, on); err != nil {
		return err
	}
	if on {
		fmt.Printf("%s è ora superamministratore dell'istanza\n", *email)
	} else {
		fmt.Printf("%s non è più superamministratore dell'istanza\n", *email)
	}
	return nil
}

// cmdTenantApplyModel applica un modello di partenza a un'organizzazione che esiste già (per esempio
// «Demand snello, valutazioni nel progetto»): nuove versioni dei processi e tipi nuovi, niente di
// cancellato; le richieste già avviate restano sulla loro versione. Senza password, audit «sistema».
func cmdTenantApplyModel(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("tenant apply-model", flag.ContinueOnError)
	slug := fs.String("slug", "", "identificativo del tenant")
	model := fs.String("model", "", "chiave del modello (es. "+api.LeanModelKey+")")
	cfg, err := config.Load(fs, args)
	if err != nil {
		return err
	}
	if *slug == "" || *model == "" {
		return errors.New("uso: regia tenant apply-model --slug acme --model " + api.LeanModelKey)
	}
	rt, err := start(ctx, cfg, newLogger(cfg))
	if err != nil {
		return err
	}
	defer rt.close()
	var res *api.ModelResult
	if err := tenant.Apply(ctx, rt.db, *slug, func(tx pgx.Tx, adminID string) error {
		res, err = api.ApplyModelFull(ctx, tx, adminID, *model)
		return err
	}); err != nil {
		return err
	}
	fmt.Printf("Modello %s applicato al tenant %s\n", *model, *slug)
	var lean *reviews.LeanResult
	if res != nil {
		lean = res.Lean
		if dp := res.DemandProject; dp != nil {
			for _, it := range dp.Items {
				state := "già presente"
				if it.New {
					state = "nuovo"
				}
				fmt.Printf("  %s (%s): %s\n", it.Name, it.Kind, state)
			}
			if len(dp.Skipped) > 0 {
				fmt.Printf("  lasciati com'erano (bozza aperta o processo diverso dal previsto): %s\n", strings.Join(dp.Skipped, "; "))
			}
		}
	}
	if lean != nil {
		fmt.Printf("  tipi di valutazione nuovi: %s\n", listOrDash(lean.Types))
		fmt.Printf("  nuove versioni dei processi: %s\n", listOrDash(lean.Processes))
		if len(lean.Skipped) > 0 {
			fmt.Printf("  lasciati com'erano (hanno una bozza aperta): %s\n", strings.Join(lean.Skipped, ", "))
		}
	}
	return nil
}

func listOrDash(xs []string) string {
	if len(xs) == 0 {
		return "nessuno"
	}
	return strings.Join(xs, ", ")
}
