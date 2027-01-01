// Il controllo vive nell'immagine, così una ricostruzione può usarlo
// anche con versioni precedenti del binario di Regia.
package main

import (
	"net/http"
	"os"
	"time"
)

func main() {
	if !healthy("http://127.0.0.1:8080") {
		os.Exit(1)
	}
}

// La sonda deve interrogare solo il processo locale. Un proxy o un
// reindirizzamento potrebbero rispondere anche se Regia non è disponibile.
func healthy(base string) bool {
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Get(base + "/healthz")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusOK
}
