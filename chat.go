package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type chatClient struct {
	endpoint   string
	model      string
	key        string
	httpClient *http.Client
}

func newChatClient() (*chatClient, error) {
	base := strings.TrimSpace(os.Getenv("BASE_URL"))
	model := strings.TrimSpace(os.Getenv("MODEL"))
	key := strings.TrimSpace(os.Getenv("API_KEY"))
	for name, value := range map[string]string{"BASE_URL": base, "MODEL": model, "API_KEY": key} {
		if value == "" || value == "..." {
			return nil, fmt.Errorf("задайте %s в .env", name)
		}
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("BASE_URL должен содержать адрес HTTP(S) без параметров и учётных данных")
	}
	return &chatClient{
		endpoint: u.JoinPath("chat", "completions").String(),
		model:    model,
		key:      key,
		httpClient: &http.Client{
			Timeout:       5 * time.Minute,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
}

func (c *chatClient) complete(ctx context.Context, query string) (string, error) {
	data, err := json.Marshal(chatRequest{
		Model:    c.model,
		Messages: []message{{Role: "user", Content: query}},
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API модели вернул код %d", resp.StatusCode)
	}

	const maxReply = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil {
		return "", err
	}
	var reply chatResponse
	if len(raw) > maxReply || json.Unmarshal(raw, &reply) != nil || len(reply.Choices) == 0 {
		return "", errors.New("некорректный ответ API")
	}
	text := reply.Choices[0].Message.Content
	if strings.TrimSpace(text) == "" {
		return "", errors.New("пустой ответ модели")
	}
	return text, nil
}
