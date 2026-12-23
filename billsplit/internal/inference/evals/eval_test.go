//go:build evals

package evals_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/inference"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	fixtureDir        = "testdata"
	minTitleScore     = 0.8
	titleQuestion     = "Does the title satisfy the criteria?"
	defaultModel      = "deepseek-flash"
	defaultAPIBaseURL = "https://api.deepseek.com"
	// maxImageBytes is the decoded image limit of the production handler.
	maxImageBytes = 5 << 20
)

var (
	imageExtensions = []string{".png", ".jpg", ".jpeg", ".webp"}
	// imageTypes are the content types that the production handler accepts.
	imageTypes = []string{"image/jpeg", "image/png", "image/webp"}
)

type fixture struct {
	Amount          string `json:"amount"`
	Currency        string `json:"currency"`
	TitleCriteria   string `json:"titleCriteria"`
	ExpectUserError bool   `json:"expectUserError"`
}

func TestExpenseImageEvals(t *testing.T) {
	deepSeekKey := os.Getenv("DEEPSEEK_API_KEY")
	typeSafeKey := os.Getenv("TYPESAFE_API_KEY")
	if deepSeekKey == "" || typeSafeKey == "" {
		require.FailNow(t, "DEEPSEEK_API_KEY and TYPESAFE_API_KEY are required")
	}

	checkFixtureFiles(t)
	images := findImages(t)
	if len(images) == 0 {
		require.FailNow(t, "no fixtures found")
	}

	client := inference.NewDeepSeek(
		deepSeekKey,
		envOr("DEEPSEEK_BASE_URL", defaultAPIBaseURL),
		envOr("DEEPSEEK_MODEL", defaultModel),
		nil,
	)

	for _, name := range images {
		t.Run(name, func(t *testing.T) {
			want := readFixture(t, name)
			image, err := os.ReadFile(filepath.Join(fixtureDir, name))
			require.NoError(t, err)

			require.LessOrEqual(t, len(image), maxImageBytes,
				"production rejects this image: it is larger than 5 MiB")
			mimeType := http.DetectContentType(image)
			require.Contains(t, imageTypes, mimeType,
				"production rejects this image: it is not a JPEG, PNG or WebP")

			got, err := client.InferExpense(t.Context(), image, mimeType)
			require.NoError(t, err)

			if want.ExpectUserError {
				assert.NotEmpty(t, got.UserError)
				assert.Empty(t, got.Amount)
				return
			}

			assert.Empty(t, got.UserError)
			assert.Equal(t, want.Amount, got.Amount)
			assert.Equal(t, want.Currency, got.Currency)
			if want.TitleCriteria == "" {
				return
			}
			require.NotEmpty(t, got.Title)

			state := fmt.Sprintf("Title: %s\nCriteria: %s", got.Title, want.TitleCriteria)
			score, err := jevYesProbability(t.Context(), typeSafeKey, state, titleQuestion)
			require.NoError(t, err)
			assert.GreaterOrEqual(t, score, minTitleScore,
				"title %q scored %.2f against criteria %q", got.Title, score, want.TitleCriteria)
		})
	}
}

// checkFixtureFiles fails the test for a file that no subtest would read: a
// result without an image, or a file of another kind.
func checkFixtureFiles(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(fixtureDir)
	require.NoError(t, err)

	withImage := map[string]bool{}
	for _, name := range findImages(t) {
		withImage[strings.TrimSuffix(name, filepath.Ext(name))+".json"] = true
	}
	for _, entry := range entries {
		name := entry.Name()
		switch {
		case name == ".gitkeep" || slices.Contains(imageExtensions, strings.ToLower(filepath.Ext(name))):
		case filepath.Ext(name) == ".json":
			assert.True(t, withImage[name], "%s has no matching image", name)
		default:
			assert.Fail(t, "unsupported file in testdata", name)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

// findImages returns the file names of the fixture images.
func findImages(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(fixtureDir)
	require.NoError(t, err)

	var names []string
	for _, entry := range entries {
		if slices.Contains(imageExtensions, strings.ToLower(filepath.Ext(entry.Name()))) {
			names = append(names, entry.Name())
		}
	}
	return names
}

// readFixture reads the expected result for an image. An unknown field fails
// the test, so that a misspelt key cannot silently drop a check.
func readFixture(t *testing.T, imageName string) fixture {
	t.Helper()
	path := filepath.Join(fixtureDir, strings.TrimSuffix(imageName, filepath.Ext(imageName))+".json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var f fixture
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	require.NoError(t, decoder.Decode(&f), "decode %s", path)
	return f
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
