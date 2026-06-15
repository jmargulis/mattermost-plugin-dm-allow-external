package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
)

type dmRequest struct {
	SenderID    string `json:"sender_id"`
	RecipientID string `json:"recipient_id"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("failed to write response: %v", err)
	}
}

func handler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	token := ""
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		token = strings.TrimPrefix(auth, "Bearer ")
	}

	var req dmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		log.Printf("failed to decode request body: %v", err)
	} else {
		log.Printf("token=%q sender=%s recipient=%s", token, req.SenderID, req.RecipientID)
	}

	switch token {
	case "allow":
		writeJSON(w, http.StatusOK, map[string]any{"allowed": true, "cache_seconds": 1})
	case "reject":
		writeJSON(w, http.StatusOK, map[string]any{"allowed": false, "cache_seconds": 1})
	case "400":
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":   "invalid_request",
			"message": "Both sender_id and recipient_id are required.",
			"fields":  []string{"recipient_id"},
		})
	case "401":
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error":   "unauthorized",
			"message": "Invalid or missing authorization token.",
		})
	case "403":
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":   "forbidden",
			"message": "The provided token does not have permission to access this resource.",
		})
	case "404":
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error":   "user_not_found",
			"message": "No user found matching the provided sender_id.",
			"fields":  []string{"sender_id"},
		})
	case "500":
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error":   "internal_error",
			"message": "An unexpected error occurred. Please try again later.",
		})
	case "503":
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error":   "service_unavailable",
			"message": "Upstream permission service is temporarily unavailable.",
		})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"allowed": true, "cache_seconds": 1})
	}
}

func main() {
	srv := &http.Server{
		Addr:              ":9200",
		Handler:           http.DefaultServeMux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	http.HandleFunc("/api/v1/dm-permission", handler)
	log.Println("Test DM permission server listening on :9200")
	log.Fatal(srv.ListenAndServe())
}
