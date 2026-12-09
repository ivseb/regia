-- Il campo calcolato (engine/fields_calcolati.go, docs/campi.md): il suo valore non si scrive, si ricava da altri campi
-- dello stesso elemento, con una tabella a due entrate (tipo di intervento x criticita' = classe di sicurezza) oppure
-- con una percentuale di un altro campo numerico. La formula sta in settings.formula; il valore calcolato sta in
-- elements.fields come quello di ogni altro campo (testo per la tabella, numero per la percentuale).
alter table field_defs drop constraint field_defs_data_type_check;
alter table field_defs add constraint field_defs_data_type_check check (data_type in (
  'string','text','integer','decimal','boolean','date','datetime','duration','money','url',
  'enum','state','version','member','group','element','computed'));
