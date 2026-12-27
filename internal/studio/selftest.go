package studio

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/architecture"
)

func (c *projectCatalog) selfTest(w http.ResponseWriter, r *http.Request, host string) {
	if !validStudioPost(r, host) {
		http.Error(w, "Forbidden", 403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256)
	var request struct {
		Confirm bool `json:"confirm"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(&request) != nil || dec.Decode(new(any)) != io.EOF || !request.Confirm {
		http.Error(w, "Confirmation explicite requise", 400)
		return
	}
	if !c.mu.TryLock() {
		http.Error(w, "Un autre contrôle est en cours", 409)
		return
	}
	defer c.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	report, err := architecture.SelfTest(ctx)
	if err != nil {
		http.Error(w, "L’autotest n’a pas abouti. Vérifiez Python 3 avec le contrôle en terminal.", 500)
		return
	}
	writeReviewJSON(w, report)
}
