package inference

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestParseModelOutput(t *testing.T) {
	generic := Result{UserError: GenericUserError}
	tests := []struct {
		name string
		raw  string
		want Result
	}{
		{"all fields", `{"amount":"1.23","currency":"GBP","title":"Coffee"}`, Result{Amount: "1.23", Currency: "GBP", Title: "Coffee"}},
		{"pads one decimal", `{"amount":"4.5"}`, Result{Amount: "4.50"}},
		{"numeric amount", `{"amount":4.5}`, Result{Amount: "4.50"}},
		{"integer amount", `{"amount":"500"}`, Result{Amount: "500.00"}},
		{"spaces around amount", `{"amount":" 12.30 "}`, Result{Amount: "12.30"}},
		{"code fence", "```json\n{\"amount\":\"1.23\"}\n```", Result{Amount: "1.23"}},
		{"user error wins", `{"amount":"1.23","userError":"Two transactions."}`, Result{UserError: "Two transactions."}},
		{"user error only", `{"userError":"No amount is visible."}`, Result{UserError: "No amount is visible."}},
		{"thousands separator", `{"amount":"1,234.56"}`, generic},
		{"currency symbol", `{"amount":"£1.23"}`, generic},
		{"three decimals", `{"amount":"12.345"}`, generic},
		{"zero", `{"amount":"0"}`, generic},
		{"negative", `{"amount":"-5.00"}`, generic},
		{"empty object", `{}`, generic},
		{"not json", `not json`, generic},
		{"lower case currency", `{"amount":"1.00","currency":"gbp"}`, Result{Amount: "1.00", Currency: "GBP"}},
		{"symbol as currency", `{"amount":"1.00","currency":"£"}`, Result{Amount: "1.00"}},
		{"word as currency", `{"amount":"1.00","currency":"POUNDS"}`, Result{Amount: "1.00"}},
		{"blank title", `{"amount":"1.00","title":"   "}`, Result{Amount: "1.00"}},
		{"trims title", `{"amount":"1.00","title":"  Tesco  "}`, Result{Amount: "1.00", Title: "Tesco"}},
		{"non-string title", `{"amount":"1.00","title":123}`, Result{Amount: "1.00"}},
		{"non-string currency", `{"amount":"1.00","currency":826}`, Result{Amount: "1.00"}},
		{"null user error", `{"amount":"1.00","userError":null}`, Result{Amount: "1.00"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ParseModelOutput(tt.raw))
		})
	}
}

func TestParseModelOutput_CutsTitleByCharacter(t *testing.T) {
	got := ParseModelOutput(`{"amount":"1.00","title":"` + strings.Repeat("é", 100) + `"}`)

	assert.Equal(t, 80, utf8.RuneCountInString(got.Title))
	assert.True(t, utf8.ValidString(got.Title))
}

func TestParseModelOutput_CutsUserErrorByCharacter(t *testing.T) {
	got := ParseModelOutput(`{"userError":"` + strings.Repeat("é", 300) + `"}`)

	assert.Equal(t, 200, utf8.RuneCountInString(got.UserError))
	assert.True(t, utf8.ValidString(got.UserError))
}
