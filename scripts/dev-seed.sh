#!/usr/bin/env bash
# Dati di prova per lo sviluppo locale. Credenziali SOLO di sviluppo, uguali per tutti.
# Tenant "demo" e "altro" con lo stesso amministratore (un consulente su due clienti),
# più le persone della fetta verticale del demand nel tenant "demo".
set -euo pipefail
DATA=${DATA:-./data}
# Su un'istanza di prova raggiungibile da fuori si passa una password robusta in REGIA_DEV_PASSWORD.
PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}
export REGIA_ADMIN_PASSWORD=$PW REGIA_MEMBER_PASSWORD=$PW
M=${M:-./bin/regia-dev}
$M tenant create --company=false --data "$DATA" --slug demo  --name "Demo S.p.A."   --admin-email admin@demo.test --admin-name "Admin Demo" || true
$M tenant create --company=false --data "$DATA" --slug altro --name "Altro Cliente" --admin-email admin@demo.test || true
# Tenant vuoto per provare il primo avvio guidato (nessun dato, solo il provisioning di partenza); solo l'account avvio@.
$M tenant create --data "$DATA" --slug avvio --name "Primo Avvio S.r.l." --admin-email avvio@demo.test --admin-name "Admin Avvio" || true
# Superamministratore dell'istanza (crea le organizzazioni dall'interfaccia): solo l'amministratore del seed.
$M platform-admin grant --data "$DATA" --email admin@demo.test
$M tenant provision --data "$DATA" --slug demo
$M tenant provision --data "$DATA" --slug altro
$M tenant provision --data "$DATA" --slug avvio
# Organizzazione con il modello classico: le valutazioni sulla richiesta (come «demo»), per confrontarla con
# un'organizzazione portata al modello «Demand snello, valutazioni nel progetto» (regia tenant apply-model).
$M tenant create --company=false --data "$DATA" --slug classica --name "Classica S.p.A." --admin-email admin@demo.test || true
$M tenant provision --data "$DATA" --slug classica
# Tenant per provare l'ambiente di prova (la prova «prova-prova» la crea il test e2e); solo l'account prova@.
$M tenant create --company=false --data "$DATA" --slug prova --name "Azienda con prova S.r.l." --admin-email prova@demo.test --admin-name "Admin Prova" || true
$M tenant provision --data "$DATA" --slug prova
# Organizzazione d'esempio per i pannelli DevSecOps: quattro prodotti inventati con rami, pipeline, rilasci e
# installazioni che divergono (internal/modules/devsecops/scenarios). Le date si contano da oggi: rifacendo
# «regia dev scenari» tornano fresche.
$M tenant create --company=false --data "$DATA" --slug esempio --name "Spedizioni d'esempio" --admin-email admin@demo.test || true
$M tenant provision --data "$DATA" --slug esempio
$M dev scenari --data "$DATA" --slug esempio
# Organizzazione d'esempio del processo regolato (modello «SDLC regolato», regia tenant apply-model): un'azienda
# di servizi inventata, con il processo regolato acceso e pochi dati che lo mostrano (scripts/dev-demo-regulated.sh).
# Gli account sono gli stessi delle altre organizzazioni; qui hanno i ruoli e i gruppi del processo regolato.
$M tenant create --company=false --data "$DATA" --slug regolato --name "Esempio regolato" --admin-email admin@demo.test || true
$M tenant provision --data "$DATA" --slug regolato
$M tenant apply-model --data "$DATA" --slug regolato --model regulated_sdlc
$M member add --data "$DATA" --tenant demo --email richiedente@demo.test --name "Luca Neri"   --type requester --roles requester || true
$M member add --data "$DATA" --tenant demo --email dm@demo.test          --name "Sara Villa"  --roles editor --groups "Demand management" || true
$M member add --data "$DATA" --tenant demo --email sponsor@demo.test     --name "Marta Ferri" --roles viewer || true
$M member add --data "$DATA" --tenant demo --email pmo@demo.test         --name "Davide Costa" --roles editor,portfolio_manager --groups PMO || true
# Il team lead (e PM di PRJ-1) lavora sulla board: crea story e commenta i suoi epic, quindi «editor».
$M member add --data "$DATA" --tenant demo --email lead@demo.test       --name "Paolo Riva"  --roles editor || true
$M member add --data "$DATA" --tenant demo --email arch@demo.test        --name "Elena Conti" --roles architect || true
$M member add --data "$DATA" --tenant demo --email finanza@demo.test     --name "Giulia Bassi" --roles editor,finance || true
# Sviluppatori dei team Web e Integrazioni (work management, piano passo 18).
$M member add --data "$DATA" --tenant demo --email dev@demo.test         --name "Anna Moretti" --roles editor || true
$M member add --data "$DATA" --tenant demo --email dev2@demo.test        --name "Marco Ricci"  --roles editor || true
# Team valutatori (piano, passo 4): i gruppi li crea il pacchetto di partenza delle valutazioni.
$M member add --data "$DATA" --tenant demo --email sicurezza@demo.test    --name "Giulia Sala"    --roles assessor,security_ops --groups Sicurezza --units security || true
$M member add --data "$DATA" --tenant demo --email architetture@demo.test --name "Marco Gallo"    --roles assessor --groups Architetture --units architecture || true
$M member add --data "$DATA" --tenant demo --email dpo@demo.test          --name "Chiara Russo"   --roles assessor,dpo --groups "Privacy (DPO)" --units privacy || true
$M member add --data "$DATA" --tenant demo --email compliance@demo.test   --name "Andrea Fontana" --roles assessor --groups Compliance --units compliance || true
# Rischi e incidenti (piano, passo 20): i gruppi li crea il provisioning del modulo dei rischi.
$M member add --data "$DATA" --tenant demo --email rischi@demo.test       --name "Federica Gatti" --roles risk_manager --groups "Risk management" || true
$M member add --data "$DATA" --tenant demo --email rischi2@demo.test      --name "Luigi Marino"   --roles risk_manager --groups "Risk management" || true
$M member add --data "$DATA" --tenant demo --email incidenti@demo.test    --name "Stefano Longo"  --roles incident_manager --groups "Incident management" || true
# Conformità (piano, passo 20): compliance officer nel gruppo Compliance e auditor in sola lettura.
$M member add --data "$DATA" --tenant demo --email conformita@demo.test   --name "Laura Greco"    --roles compliance_officer --groups Compliance --units compliance || true
$M member add --data "$DATA" --tenant demo --email revisore@demo.test     --name "Franco Bassi"   --roles auditor || true
# Rilasci: release manager (pianifica i rilasci, collega gli elementi a mano, genera la certificazione).
$M member add --data "$DATA" --tenant demo --email rilasci@demo.test      --name "Irene Fabbri"   --roles release_manager || true
# Un nome per ogni ruolo operativo («Chi fa cosa», docs/development/who-does-what.md): nessuna azione dei moduli
# resta al solo amministratore. Test: chi scrive i casi e chi li esegue; continuità, revisione degli accessi
# e regole DevSecOps hanno il loro responsabile.
$M member add --data "$DATA" --tenant demo --email test@demo.test         --name "Silvia Marchetti" --roles test_manager || true
$M member add --data "$DATA" --tenant demo --email collaudo@demo.test     --name "Roberto Fiore"    --roles tester || true
$M member add --data "$DATA" --tenant demo --email continuita@demo.test   --name "Elisa Rinaldi"    --roles continuity_manager || true
$M member add --data "$DATA" --tenant demo --email accessi@demo.test      --name "Matteo Ferrara"   --roles access_manager || true
$M member add --data "$DATA" --tenant demo --email devsecops@demo.test    --name "Valerio Pace"     --roles devsecops_admin || true
# Persone dell'organizzazione «regolato»: dopo quelle delle altre, perché gli account sono gli stessi.
$M member add --data "$DATA" --tenant regolato --email richiedente@demo.test    --name "Luca Neri"       --type requester --roles requester || true
$M member add --data "$DATA" --tenant regolato --email dm@demo.test             --name "Sara Villa"      --roles editor || true
$M member add --data "$DATA" --tenant regolato --email sponsor@demo.test        --name "Marta Ferri"     --roles viewer || true
$M member add --data "$DATA" --tenant regolato --email pmo@demo.test            --name "Davide Costa"    --roles editor,portfolio_manager --groups PMO || true
$M member add --data "$DATA" --tenant regolato --email lead@demo.test           --name "Paolo Riva"      --roles editor || true
$M member add --data "$DATA" --tenant regolato --email dev@demo.test            --name "Anna Moretti"    --roles editor || true
$M member add --data "$DATA" --tenant regolato --email arch@demo.test           --name "Elena Conti"     --roles architect --groups Architetture --units architecture || true
$M member add --data "$DATA" --tenant regolato --email architetture@demo.test   --name "Marco Gallo"     --roles assessor --groups Architetture --units architecture || true
$M member add --data "$DATA" --tenant regolato --email sicurezza@demo.test      --name "Giulia Sala"     --roles assessor,security_ops --groups Sicurezza --units security || true
$M member add --data "$DATA" --tenant regolato --email dpo@demo.test            --name "Chiara Russo"    --roles assessor,dpo --groups "Privacy (DPO)" --units privacy || true
$M member add --data "$DATA" --tenant regolato --email compliance@demo.test     --name "Andrea Fontana"  --roles assessor --groups "Compliance,Privacy (DPO)" --units compliance,privacy || true
$M member add --data "$DATA" --tenant regolato --email rilasci@demo.test        --name "Irene Fabbri"    --roles release_manager || true
$M member add --data "$DATA" --tenant regolato --email devsecops@demo.test      --name "Valerio Pace"    --roles devsecops_admin --groups Sicurezza --units security || true
$M member add --data "$DATA" --tenant regolato --email test@demo.test           --name "Silvia Marchetti" --roles test_manager || true
$M member add --data "$DATA" --tenant regolato --email rischi@demo.test         --name "Federica Gatti"  --roles risk_manager --groups "Risk management" || true
echo "Accessi di sviluppo (password in questo file): admin@, richiedente@, dm@, sponsor@, pmo@, lead@, arch@, finanza@, dev@, dev2@, sicurezza@, architetture@, dpo@, compliance@, conformita@, revisore@, rischi@, rischi2@, incidenti@, rilasci@, test@, collaudo@, continuita@, accessi@, devsecops@demo.test"
