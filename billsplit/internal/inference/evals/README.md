# Expense image inference evals

These evals send real images to DeepSeek and check the result. They call paid
APIs, so `go test` does not run them: the files have the `evals` build tag.

## Run

From `billsplit/`:

```sh
DEEPSEEK_API_KEY=... TYPESAFE_API_KEY=... make eval
```

| Variable | Required | Default |
| --- | --- | --- |
| `DEEPSEEK_API_KEY` | yes | |
| `TYPESAFE_API_KEY` | yes | |
| `DEEPSEEK_MODEL` | no | `deepseek-flash` |
| `DEEPSEEK_BASE_URL` | no | `https://api.deepseek.com` |
| `TYPESAFE_BASE_URL` | no | `https://api.typesafe.ai` |

TypeSafe's Jev model judges whether a title satisfies its criteria. The model
version is pinned in `jev_test.go`. The pinned model, `jev-1.16.0`, is the
long-term-support version and is the target of `jev-preview`. `jev-latest`
points to `jev-1.14.0`.

The eval calls the inference package directly, so it does not apply the
handler's currency filter.

## Fixtures

Each fixture is two files in `testdata/`: an image,
`<name>.<png|jpg|jpeg|webp>`, and the expected result, `<name>.json`, in one of
these shapes:

```json
{ "amount": "4.50", "currency": "GBP", "titleCriteria": "Names the merchant Pret or says coffee" }
```

```json
{ "expectUserError": true }
```

`currency` and `titleCriteria` are optional. An absent `currency` means that
the reply must have no currency.

The browser sends a JPEG with a long edge of at most 2000 px at quality 0.85,
so commit fixtures that are already scaled to that. The eval fails an image
that production rejects: larger than 5 MiB, or not a JPEG, PNG or WebP. It also
fails when `testdata/` holds a `.json` file with no image, or a file of another
kind.

Fixture images are committed to git. Use only images that can be stored in the
repository: remove or cover names, account numbers and card numbers.

## Pass rule

Each fixture must pass in 3 consecutive runs. Correct a failure in the prompt,
not in the fixture or the threshold.

## Cases to cover

- Printed receipt, clear total
- Receipt photo at an angle or in low light
- Bank app screenshot, one transaction
- Bank app screenshot, list of transactions (expect `userError`)
- Image with no currency symbol (expect amount, no currency)
- Ambiguous `$` (expect amount, no currency)
- Non-GBP currency with a clear code
- Image that is not an expense (expect `userError`)

## Current fixtures

The 14 fixtures in `testdata/` are synthetic images that a script drew. They contain no personal data. They are simpler than real photos and real screenshots, so they give a baseline only. Add real images for the cases above to measure the prompt on realistic input.
