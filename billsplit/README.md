# BillSplit

A simple app to split expenses between groups of two or more people.

## Local development

1. Create a Google OAuth web client in the Google Cloud console.
2. Add `http://localhost:8080` as an authorized JavaScript origin.
3. Export the client ID: `export GOOGLE_CLIENT_ID=<client-id>`.
4. Run `make up`.

## Migration to user IDs

Use these steps to move the stored data from username keys to user ID keys.
Do the steps in this order.

1. Stop the app.
2. Run `migrate-ids -dry-run` and read the output.
3. Run `migrate-ids`. Record the timestamp that it prints.
4. Deploy the new version.
5. Ask each user to sign in again.

If `migrate-ids` stops with an error after it printed a timestamp, run `migrate-ids -resume <timestamp>`.

To roll back, copy each object from `backups/<timestamp>/` to its original key, then deploy the old version.
Do not copy `id-map.json`.

`migrate-ids` needs these environment variables: `S3_BUCKET`, `JWT_SECRET` and the AWS credentials.
The command does not use `JWT_SECRET`, but the configuration requires it.
`-backup-dir <dir>` also writes the backup to a local directory.
