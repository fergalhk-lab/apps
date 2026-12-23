package inference

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultTimeout = 45 * time.Second

	maxReplyBytes        = 1 << 20
	maxErrorBodyBytes    = 2048
	maxErrorMessageRunes = 300
)

const prompt = `You read an image of an expense, such as a receipt, an invoice or a payment screenshot.
Return one JSON object with the keys "amount", "currency", "title" and "userError", and no other text.

- "amount": the total paid, as a plain decimal with a dot, with no currency symbol and no thousands separator. Read the number format from the image.
- A receipt with many line items is one expense. Use the total.
- "currency": an ISO 4217 code, only when the image makes the currency certain. A "$" symbol alone is not certain. If not certain, omit it. Never guess.
- "title": a short description of at most 60 characters. Infer it freely from context such as the merchant, the location or the time.
- "userError": one short sentence for the user. Set it, and omit the other keys, when no amount is visible, when the image shows more than one transaction, when the image shows a refund or an incoming payment, or when the image is not an expense.`

// DeepSeek reads expenses from images with the DeepSeek chat completions API.
type DeepSeek struct {
	apiKey     string
	baseURL    string
	model      string
	httpClient *http.Client
}

// NewDeepSeek returns a DeepSeek client.
// httpClient nil means a client with a 45 second timeout.
func NewDeepSeek(apiKey, baseURL, model string, httpClient *http.Client) *DeepSeek {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	return &DeepSeek{apiKey: apiKey, baseURL: strings.TrimRight(baseURL, "/"), model: model, httpClient: httpClient}
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role string `json:"role"`
	// Content is a string or a []contentPart.
	Content any `json:"content"`
}

type contentPart struct {
	Type     string   `json:"type"`
	ImageURL imageURL `json:"image_url"`
}

type imageURL struct {
	URL string `json:"url"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// InferExpense asks the model to read the expense in image. Errors do not
// contain the image.
func (d *DeepSeek) InferExpense(ctx context.Context, image []byte, mimeType string) (Result, error) {
	dataURL := "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(image)
	body, err := json.Marshal(chatRequest{
		Model: d.model,
		Messages: []chatMessage{
			{Role: "system", Content: prompt},
			{Role: "user", Content: []contentPart{{Type: "image_url", ImageURL: imageURL{URL: dataURL}}}},
		},
	})
	if err != nil {
		return Result{}, fmt.Errorf("encode inference request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("build inference request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+d.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("send inference request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Result{}, statusError(resp)
	}
	var reply chatResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReplyBytes)).Decode(&reply); err != nil {
		return Result{}, fmt.Errorf("decode inference response: %w", err)
	}
	if len(reply.Choices) == 0 {
		return Result{}, errors.New("inference response has no choices")
	}
	return ParseModelOutput(reply.Choices[0].Message.Content), nil
}

// statusError describes a non-2xx reply. Only the API's own error message is
// taken from the body, because the rest of it may echo the request.
func statusError(resp *http.Response) error {
	var reply struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	err := json.NewDecoder(io.LimitReader(resp.Body, maxErrorBodyBytes)).Decode(&reply)
	if err != nil || reply.Error.Message == "" {
		return fmt.Errorf("inference request returned status %d", resp.StatusCode)
	}
	return fmt.Errorf("inference request returned status %d: %s",
		resp.StatusCode, truncateRunes(reply.Error.Message, maxErrorMessageRunes))
}
