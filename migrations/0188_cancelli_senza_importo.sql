-- Verifica di usabilità: i cancelli di fase e le change request dei progetti non hanno un importo.
--
-- Si aprivano con importo zero, e le decisioni mostravano «Importo 0 €». Le nuove richieste di
-- approvazione con importo zero non lo portano più (engine/approval/approval.go, OpenSubject); qui
-- si toglie lo zero da quelle già aperte di questi due soggetti. Le altre (budget, trasferimenti)
-- restano come sono.

update approval_requests set amount_cents = null
where amount_cents = 0 and subject in ('phase_gate', 'change_request');
