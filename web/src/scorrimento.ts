// Scorrimento della pagina dopo una navigazione. Il router, di suo, riporta la pagina in cima a ogni
// cambio di indirizzo, anche quando cambia solo la scheda o un filtro (?scheda=…, ?tab=…): chi aveva
// scorso fino alla barra delle schede si ritrovava in cima senza vedere la scheda aperta. Sulla stessa
// pagina (stesso percorso) lo scorrimento resta dov'è; cambiando pagina si parte dall'alto, e con
// «indietro» si torna alla posizione di prima (ripristino dello scorrimento del router).
let percorsoPrecedente: string | null = null;
export function scorrimentoDaGestire({ location }: { location: { pathname: string; hash?: string } }): boolean {
  const stessaPagina = percorsoPrecedente === location.pathname;
  percorsoPrecedente = location.pathname;
  // Un'ancora (#sezione) sulla stessa pagina deve ancora portare alla sezione.
  return !stessaPagina || !!location.hash;
}
