-- Correzioni di usabilità, quinta ondata.
--
-- Gestire le vulnerabilità (devsecops.vuln) non viene più da devsecops.admin: chi configura
-- DevSecOps solo perché è architetto (architecture.write ⇒ devsecops.admin) non chiude le
-- critiche e non segna i falsi positivi. I ruoli che hanno devsecops.admin scritto fra i loro
-- permessi (il «Responsabile DevSecOps» e quelli fatti a mano) lo ricevono in modo esplicito
-- e non perdono nulla.
update roles set permissions = permissions || array['devsecops.vuln']
  where permissions @> array['devsecops.admin'] and not permissions @> array['devsecops.vuln'];

-- «Sicurezza operativa» segnala anche rischi e incidenti (risk.report): chi vede i problemi per
-- primo li porta nel registro; titolare, residuo e trattamento restano al risk manager.
update roles set permissions = permissions || array['risk.report']
  where key = 'security_ops' and not permissions @> array['risk.report'];
