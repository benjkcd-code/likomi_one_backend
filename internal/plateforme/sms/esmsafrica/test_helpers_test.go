package esmsafrica

import (
	"encoding/json"
	"net/http"
)

func decodeRequest(r *http.Request, destination any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(destination)
}
