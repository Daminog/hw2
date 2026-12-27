package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type question struct {
	Query string `json:"query"`
}

type answer struct {
	Answer string `json:"answer"`
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (c *chatClient) ask(w http.ResponseWriter, r *http.Request) {
	const maxQuestion = 1 << 20
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxQuestion))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "Слишком большой запрос"})
		return
	}

	var q question
	if err != nil || json.Unmarshal(body, &q) != nil || strings.TrimSpace(q.Query) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Укажите непустую строку query"})
		return
	}

	text, err := c.complete(r.Context(), q.Query)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": "Модель не ответила вовремя"})
	case err != nil:
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Не удалось получить ответ модели"})
	default:
		writeJSON(w, http.StatusOK, answer{Answer: text})
	}
}

func routes(client *chatClient) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /ask", client.ask)
	return mux
}

func main() {
	client, err := newChatClient()
	if err != nil {
		log.Fatal(err)
	}
	server := http.Server{
		Addr:              ":5555",
		Handler:           routes(client),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("Сервис запущен на %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
