package testdata

import (
	"encoding/json"
	"net/http"
)

// HandleCheckoutEndpoint processes customer checkouts via HTTP POST.
func HandleCheckoutEndpoint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var acc Account
	if err := json.NewDecoder(r.Body).Decode(&acc); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	res, err := ProcessAccountCheckout(&acc, 100.0)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(res))
}
