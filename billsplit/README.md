# BillSplit

A simple app to split expenses between groups of two or more people.

## Local development

1. Create a Google OAuth web client in the Google Cloud console.
2. Add `http://localhost:8080` as an authorized JavaScript origin.
3. Export the client ID: `export GOOGLE_CLIENT_ID=<client-id>`.
4. Run `make up`.

## Money migration (temporary)

Stored amounts change from decimal numbers to integer minor units. `migrate-money` backs up the objects under `groups/` and converts them. It must run with the same environment as the app (`S3_BUCKET`, `JWT_SECRET`, AWS credentials and region) while the app is stopped. The image contains it at `/usr/local/bin/migrate-money`. To take a backup without converting anything, run `migrate-money --backup-only`.

1. Stop the app, including anything else that writes to the bucket.
2. Run `migrate-money --dry-run` and read the report. It lists each object that would change, each balance that would differ, and each object that would fail.
3. Run `migrate-money`. Note the backup prefix it prints, `backups/money-<timestamp>/`. If it reports any failure, do not deploy the new version until the failure is resolved.
4. Deploy the new version.

To go back, copy `backups/money-<timestamp>/groups/` over `groups/` and deploy the old version. Use the backup from the first run that converted objects: later runs back up objects that are already converted. Changes made with the new version are lost, and the old version cannot read groups created with it.

After the migration, delete `cmd/migrate-money`, its build steps in the `Dockerfile` and `Makefile`, and this section.
