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
version is pinned in `jev_test.go`.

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
