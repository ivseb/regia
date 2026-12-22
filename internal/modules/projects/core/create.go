package core

// FirstErr restituisce err se c'è, altrimenti fallback.
func FirstErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}
