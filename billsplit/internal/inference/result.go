// Package inference reads an expense from an image with a vision model.
package inference

import (
	"encoding/json"
	"regexp"
	"strings"
)

// GenericUserError is shown when the model output cannot be used.
const GenericUserError = "Could not read an amount from this image. Enter the expense manually."

const (
	maxTitleRunes     = 80
	maxUserErrorRunes = 200
)

var (
	amountPattern   = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Result is the expense read from an image. It holds either Amount (with
// optional Currency and Title) or UserError, never both.
type Result struct {
	Amount    string `json:"amount,omitempty"`
	Currency  string `json:"currency,omitempty"`
	Title     string `json:"title,omitempty"`
	UserError string `json:"userError,omitempty"`
}

// ParseModelOutput applies the output rules to the raw model text. It never returns an error.
func ParseModelOutput(raw string) Result {
	var out struct {
		Amount    json.RawMessage `json:"amount"`
		Currency  json.RawMessage `json:"currency"`
		Title     json.RawMessage `json:"title"`
		UserError json.RawMessage `json:"userError"`
	}
	if err := json.Unmarshal([]byte(stripCodeFence(raw)), &out); err != nil {
		return Result{UserError: GenericUserError}
	}
	if userError := strings.TrimSpace(optionalString(out.UserError)); userError != "" {
		return Result{UserError: truncateRunes(userError, maxUserErrorRunes)}
	}
	amount, ok := normaliseAmount(out.Amount)
	if !ok {
		return Result{UserError: GenericUserError}
	}
	return Result{
		Amount:   amount,
		Currency: normaliseCurrency(optionalString(out.Currency)),
		Title:    normaliseTitle(optionalString(out.Title)),
	}
}

// stripCodeFence trims text and removes a surrounding Markdown code fence.
func stripCodeFence(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "```") {
		return text
	}
	_, body, _ := strings.Cut(text, "\n")
	return strings.TrimSuffix(body, "```")
}

// optionalString returns the string in raw, or "" when raw is absent or is not a
// JSON string.
func optionalString(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return ""
	}
	return text
}

// normaliseAmount accepts a JSON string or number and returns it with exactly
// two decimal places. It works on the text so no float rounding can occur.
func normaliseAmount(raw json.RawMessage) (string, bool) {
	text := string(raw)
	if strings.HasPrefix(text, `"`) {
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", false
		}
	}
	text = strings.TrimSpace(text)
	// A valid amount with only zero digits is zero.
	if !amountPattern.MatchString(text) || strings.Trim(text, "0.") == "" {
		return "", false
	}
	whole, fraction, _ := strings.Cut(text, ".")
	return whole + "." + fraction + strings.Repeat("0", 2-len(fraction)), true
}

func normaliseCurrency(currency string) string {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if !currencyPattern.MatchString(currency) {
		return ""
	}
	return currency
}

func normaliseTitle(title string) string {
	return truncateRunes(strings.TrimSpace(title), maxTitleRunes)
}

// truncateRunes cuts text to at most limit characters.
func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes)
}
