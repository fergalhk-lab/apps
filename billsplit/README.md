# BillSplit

A simple app to split expenses between groups of two or more people.

## End-to-end tests

Run the tests on your machine with `make e2e`. This needs Docker and access to `open.er-api.com`.

The harness starts the app and registers two users. It then runs a scenario through the HTTP API. The scenario covers login, groups, expenses, cancellation, settlement, leaving and deleting a group, and logout.
Each step prints one line. `PASS` means the step succeeded. `FAIL` means the step failed, and the run stops. `SKIP fx-conversion` means the harness could not fetch rates from the provider, so it did not check the foreign currency conversion.

### Run against a deployed instance

The image contains the `e2e-test` binary. It reads these environment variables.

| Variable | Required | Default |
|---|---|---|
| `E2E_BASE_URL` | yes | |
| `E2E_USER1_USERNAME`, `E2E_USER1_PASSWORD` | yes | |
| `E2E_USER2_USERNAME`, `E2E_USER2_PASSWORD` | yes | |
| `E2E_FX_MAX_AGE` | no | `60h` |
| `E2E_TIMEOUT` | no | `2m` |

`E2E_BASE_URL` must use `https`, unless the instance runs with `SECURE_COOKIE=false`. The longest run time is `E2E_TIMEOUT` plus 30 seconds for cleanup.

```bash
docker run --rm --entrypoint /usr/local/bin/e2e-test \
  -e E2E_BASE_URL=https://billsplit.example.com \
  -e E2E_USER1_USERNAME=... -e E2E_USER1_PASSWORD=... \
  -e E2E_USER2_USERNAME=... -e E2E_USER2_PASSWORD=... \
  <image>
```

The binary exits with 1 if a step fails or the configuration is wrong. It exits with 0 if not.

Before the first run, an operator creates the two users one time. Neither user should be an admin.

### What a run leaves behind

Each run leaves two soft-deleted group objects in S3. It leaves no users, no invites and no visible groups.

The harness deletes all groups of user 1 with the prefix `e2e-`. Do not use this prefix for real groups. Do not run two instances with the same users at the same time.
