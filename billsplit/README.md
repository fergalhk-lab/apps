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
Run `migrate-ids` from the new image, because the old image does not contain it.
Do the money migration first. `migrate-ids` reads amounts in the new format, and it stops with an error before it writes if `migrate-money` did not convert an object.
The two migrations can use one app stop: run `migrate-money`, then `migrate-ids`, then deploy the new version.

1. Run `migrate-ids -dry-run` and read the output. The dry run writes nothing, so the app can run during this step.
2. Stop the app.
3. Run `migrate-ids`. Record the timestamp that it prints.
4. Deploy the new version.
5. Ask each user to sign in again.

If `migrate-ids` stops with an error after it printed a timestamp, run `migrate-ids -resume <timestamp>`.
A run with `-resume` does not make a new backup, and it ignores `-backup-dir`.

To roll back:

1. Stop the app.
2. Copy each object from `backups/<timestamp>/` to its original key. Do not copy `id-map.json`.
3. Delete each group object that was created after the migration.
4. Deploy the old version.

A rollback removes all data that the app wrote after the migration.
If you do not delete the groups from step 3, a later `migrate-ids` run stops with an `unknown user` error.

`migrate-ids` needs these environment variables: `S3_BUCKET`, `JWT_SECRET` and the AWS credentials.
The command does not use `JWT_SECRET`, but the configuration requires it.
`-backup-dir <dir>` also writes the backup to a local directory.

The backup contains invite codes and Google account identifiers.
Delete `backups/<timestamp>/` when you are sure that you do not need a rollback.
