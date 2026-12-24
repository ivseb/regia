-- La regola del perimetro lascia passare tutto quando nessuno ha ristretto la vista, che è il caso normale. Scritta con
-- «or», il pianificatore stima invece che passi una riga su cento: sceglie cicli annidati e la lettura di decine di
-- migliaia di vulnerabilità richiede secondi. Con «case» la stima è realistica e il risultato è lo stesso. Le altre
-- tabelle con la stessa regola restano com'erano: lì la stima bassa sceglie già la strada più corta.
alter policy focused_findings on findings using (
  case when (select scope_focus()) is null then true
  else ((select scope_focus() -> 'ids') ? application_element_id::text) or ((select scope_focus() -> 'ids') ? service_id::text) end);
