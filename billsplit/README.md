# BillSplit

A simple app to split expenses between groups of two or more people.

## Local development

1. Create a Google OAuth web client in the Google Cloud console.
2. Add `http://localhost:8080` as an authorized JavaScript origin.
3. Export the client ID: `export GOOGLE_CLIENT_ID=<client-id>`.
4. Run `make up`.

## Migration from passwords

Use these steps to move existing users from password sign-in to Google sign-in.
Do the steps in this order.

1. Set `GOOGLE_CLIENT_ID` in the deployment.
2. Back up `users.json`.
3. Deploy the new version.
4. Run `link-google -username <u> -email <e>` for each existing user.
5. Ask each user to sign in with Google.

Make the backup before you deploy.
After the first write, the old version cannot sign in any user.
To roll back, you need the backup.

`link-google` needs these environment variables: `S3_BUCKET`, `JWT_SECRET` and the AWS credentials.
The command does not use `JWT_SECRET`, but the configuration requires it.

Do not run `link-google` before the deploy.
