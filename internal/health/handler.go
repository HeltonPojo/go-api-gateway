package health

import (
	"encoding/json"
	"net/http"
)

type response struct {
	Service string `json:"service"`
	Version string `json:"version"`
	Status  string `json:"status"`
}

// Handler returns a simple health check handler.
func Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response{
		Service: "api-gateway",
		Version: "0.1.0",
		Status:  "ok",
	})
}
