-- L'area di un indicatore dice chi lo legge: è una delle aree di lavoro del menu, vuota se riguarda tutti.
-- I valori della dotazione iniziale passano ai nomi delle aree; un testo libero che non è un'area diventa vuoto.
update indicators set area = case area
    when 'sicurezza' then 'devsecops'
    when 'qualita' then 'testing'
    when 'rilasci' then 'releases'
    when 'progetti' then 'projects'
    else ''
  end
where area not in ('', 'demand', 'projects', 'delivery', 'testing', 'releases', 'grc', 'devsecops', 'documents', 'architecture');
