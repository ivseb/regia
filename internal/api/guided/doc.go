// Package guided serve la guida «Scriviamola insieme»: le bozze guidate di una richiesta (/api/v1/demand/guides) e le
// impostazioni dell'organizzazione (/api/v1/tenant/guided-drafts). Chi scrive deve poter inviare
// richieste dal portale (portal.submit) o scrivere elementi; le impostazioni passano da
// shared.AdminSession. Le query sono in internal/modules/guided e il suggerimento in internal/ai.
package guided
