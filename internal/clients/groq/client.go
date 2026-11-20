package groq

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("groq api key is not configured")

type Client struct {
	apiKey     string
	baseURL    string
	model      string
	httpClient *http.Client
}

type ParsedFoodItem struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Unit   string  `json:"unit"`
}

type parseFoodResponse struct {
	Items []ParsedFoodItem `json:"items"`
}

type recipeStepsResponse struct {
	Steps []string `json:"steps"`
}

func NewClient(apiKey, baseURL, model string, timeout time.Duration) *Client {
	return &Client{
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) IsConfigured() bool {
	return c.apiKey != ""
}

func (c *Client) ParseFoodText(ctx context.Context, rawText string) ([]ParsedFoodItem, error) {
	if !c.IsConfigured() {
		return nil, ErrNotConfigured
	}

	systemPrompt := `Kamu adalah parser catatan makan anak (MPASI) Indonesia.
Ubah teks bebas orang tua menjadi JSON object dengan format persis:
{"items":[{"name":"nama bahan/makanan","amount":1,"unit":"sdm"}]}
Aturan:
- Gunakan satuan URT Indonesia yang umum: sdm, sdt, potong, butir, buah, mangkuk, gelas, genggam, lembar, ekor, porsi, g, ml.
- Jika jumlah tidak disebut (misal "sepotong", "sedikit"), estimasikan angka wajar (misal 1).
- Pisahkan makanan majemuk menjadi item bahan jika jelas (misal "nasi tim 3 sdm + hati ayam sepotong" -> 2 item).
- Jangan menghitung kalori atau gizi.`

	var out parseFoodResponse
	if err := c.chatJSON(ctx, systemPrompt, rawText, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

func (c *Client) GenerateFriendlySteps(ctx context.Context, recipeTitle string, ageMonths int, textureLabel string, baseSteps []string) ([]string, error) {
	if !c.IsConfigured() {
		return nil, ErrNotConfigured
	}

	systemPrompt := `Kamu adalah asisten dapur MPASI yang ramah untuk orang tua Indonesia.
Rapikan langkah memasak dasar agar singkat, jelas, hangat, dan sesuai tekstur usia anak.
Balas HANYA dalam JSON object dengan format:
{"steps":["langkah 1","langkah 2","langkah 3"]}
Jangan mengubah bahan atau menyebutkan angka kalori/gizi.`

	userPrompt := fmt.Sprintf("Resep: %s\nUsia anak: %d bulan\nTekstur yang aman: %s\nLangkah dasar:\n- %s",
		recipeTitle, ageMonths, textureLabel, strings.Join(baseSteps, "\n- "))

	var out recipeStepsResponse
	if err := c.chatJSON(ctx, systemPrompt, userPrompt, &out); err != nil {
		return nil, err
	}
	if len(out.Steps) == 0 {
		return baseSteps, nil
	}
	return out.Steps, nil
}

func (c *Client) chatJSON(ctx context.Context, systemPrompt, userPrompt string, dst any) error {
	payload := map[string]any{
		"model": c.model,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
		"temperature":     0.1,
		"response_format": map[string]string{"type": "json_object"},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal groq request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create groq request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call groq api: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read groq response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return fmt.Errorf("groq api status %d: %s", resp.StatusCode, string(respBytes))
	}

	var completion struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &completion); err != nil {
		return fmt.Errorf("decode groq envelope: %w", err)
	}
	if len(completion.Choices) == 0 {
		return errors.New("groq returned empty choices")
	}

	content := strings.TrimSpace(completion.Choices[0].Message.Content)
	if err := json.Unmarshal([]byte(content), dst); err != nil {
		return fmt.Errorf("decode groq json content: %w", err)
	}
	return nil
}
