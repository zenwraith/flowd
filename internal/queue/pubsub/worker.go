package pubsub

import (
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"

	"github.com/zenwraith/flowd/internal/autoreply"
	"github.com/zenwraith/flowd/internal/domain"
)

// PushHandler returns an HTTP handler that decodes Pub/Sub push envelopes and
// runs the auto-reply engine. Designed for a Cloud Run service receiving push
// deliveries from a Pub/Sub subscription.
//
// Pub/Sub push envelope:
//
//	{ "message": { "data": "<base64>", "messageId": "...", "publishTime": "..." },
//	  "subscription": "projects/.../subscriptions/..." }
//
// We return 204 on success so Pub/Sub acks the message, and 500 on engine
// errors so Pub/Sub retries (with backoff + a dead-letter cap).
func PushHandler(engine *autoreply.Engine) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var env pushEnvelope
		if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
			http.Error(w, "bad envelope", http.StatusBadRequest)
			return
		}
		data, err := base64.StdEncoding.DecodeString(env.Message.Data)
		if err != nil {
			http.Error(w, "bad data", http.StatusBadRequest)
			return
		}
		var msg domain.SystemMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			http.Error(w, "bad message", http.StatusBadRequest)
			return
		}
		if err := engine.Handle(r.Context(), msg); err != nil {
			log.Printf("worker: handle message %s: %v", msg.MessageID, err)
			http.Error(w, "engine error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

type pushEnvelope struct {
	Message struct {
		Data       string            `json:"data"`
		Attributes map[string]string `json:"attributes"`
		MessageID  string            `json:"messageId"`
	} `json:"message"`
	Subscription string `json:"subscription"`
}
