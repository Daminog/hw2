package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testClient(t *testing.T) *chatClient {
	t.Helper()
	t.Setenv("BASE_URL", "https://example.org/api/v1/")
	t.Setenv("MODEL", "demo")
	t.Setenv("API_KEY", "test-token")
	c, err := newChatClient()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Подменяем транспорт клиента, чтобы тесты не обращались к реальной модели.
type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func send(h http.Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/ask", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestAsk(t *testing.T) {
	c := testClient(t)
	c.httpClient.Transport = transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != "https://example.org/api/v1/chat/completions" {
			t.Fatalf("unexpected endpoint: %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("Content-Type") != "application/json" {
			t.Fatal("unexpected headers")
		}
		var input chatRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Fatal(err)
		}
		if input.Model != "demo" || len(input.Messages) != 1 || input.Messages[0] != (message{Role: "user", Content: "почему трава зелёная"}) {
			t.Fatalf("unexpected request: %+v", input)
		}
		w := httptest.NewRecorder()
		w.WriteString(`{"choices":[{"message":{"content":"Из-за хлорофилла."}},{"message":{"content":"Другой вариант"}}]}`)
		return w.Result(), nil
	})
	w := send(routes(c), `{"query":"почему трава зелёная"}`)
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"answer":"Из-за хлорофилла."}` {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

func TestBadRequest(t *testing.T) {
	c := testClient(t)
	c.httpClient.Transport = transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid input reached the model")
		return nil, nil
	})
	h := routes(c)
	for _, body := range []string{`{`, `{}`, `{"query":null}`, `{"query":5}`, `{"query":"  "}`, `{"query":"ok"}{}`} {
		if w := send(h, body); w.Code != 400 {
			t.Errorf("body %q: got %d", body, w.Code)
		}
	}
	if w := send(h, strings.Repeat("x", 1<<20+1)); w.Code != 413 {
		t.Errorf("oversize: got %d", w.Code)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/ask", nil))
	if w.Code != 405 {
		t.Errorf("GET: got %d", w.Code)
	}
}

func TestModelErrors(t *testing.T) {
	c := testClient(t)
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   int
	}{
		{"timeout", 0, "", 504},
		{"unauthorized", 401, "private details", 502},
		{"not JSON", 200, "html", 502},
		{"no choices", 200, `{"choices":[]}`, 502},
		{"blank answer", 200, `{"choices":[{"message":{"content":" "}}]}`, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c.httpClient.Transport = transport(func(*http.Request) (*http.Response, error) {
				if tc.status == 0 {
					return nil, context.DeadlineExceeded
				}
				w := httptest.NewRecorder()
				w.WriteHeader(tc.status)
				w.WriteString(tc.body)
				return w.Result(), nil
			})
			w := send(routes(c), `{"query":"Вопрос"}`)
			if w.Code != tc.want || strings.Contains(w.Body.String(), "private details") {
				t.Errorf("got %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestConfig(t *testing.T) {
	testClient(t)
	for _, name := range []string{"MODEL", "API_KEY", "BASE_URL"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "...")
			if _, err := newChatClient(); err == nil {
				t.Fatal("placeholder accepted")
			}
		})
	}
	t.Setenv("BASE_URL", "ftp://example.org")
	if _, err := newChatClient(); err == nil {
		t.Fatal("invalid URL accepted")
	}
}
