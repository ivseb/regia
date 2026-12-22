package knowledge

// optInt32 converte un intero facoltativo per i parametri tipizzati delle query.
func optInt32(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

// optInt converte un intero facoltativo letto da una colonna che ammette NULL.
func optInt(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}
