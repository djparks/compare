# macOS signing and notarization

The release workflow (`.github/workflows/release.yml`) signs and notarizes the
macOS app when six GitHub secrets are set. Without them, the release still
works: the Mac build is just unsigned. This page explains what signing is
for, and how to get each secret.

## What it is

When someone downloads a Mac app from the internet, macOS's Gatekeeper
checks two things before it will open it:

1. **Signing:** the app was signed by a developer Apple knows about, using a
   "Developer ID" certificate.
2. **Notarization:** Apple has automatically scanned that build for malware
   and recorded that it passed. "Stapling" attaches the result to the app,
   so the check also works offline.

**Without these**, users see "gocompare can't be opened because Apple cannot
verify it is free of malware", or a "damaged" warning. On recent macOS they
have to go to System Settings › Privacy & Security › **Open Anyway** (the old
right-click › Open trick no longer works), or run:

```
xattr -dr com.apple.quarantine gocompare.app
```

That's fine for you and a few technical users, but off-putting for anyone
else.

## What you need

- A paid **Apple Developer Program** membership, $99 a year, at
  developer.apple.com/programs. A free Apple ID can't create Developer ID
  certificates.
- A Mac with Xcode or Keychain Access.

## The six secrets

| Secret | What it is |
|---|---|
| `MACOS_CERT_P12` | Your Developer ID Application certificate and its private key, exported as a `.p12` file, then base64-encoded |
| `MACOS_CERT_PASSWORD` | The password you chose when exporting the `.p12` |
| `MACOS_SIGN_IDENTITY` | The certificate's full name, e.g. `Developer ID Application: Your Name (AB12CD34EF)` |
| `APPLE_ID` | The email address of your Apple developer account |
| `APPLE_TEAM_ID` | Your 10-character team ID, e.g. `AB12CD34EF` |
| `APPLE_APP_PASSWORD` | An app-specific password for notarization (not your real password) |

### 1. The certificate: `MACOS_CERT_P12` and `MACOS_CERT_PASSWORD`

1. Create the certificate. The easiest way is Xcode › Settings › Accounts,
   sign in, then **Manage Certificates… › + › Developer ID Application**.
   Only the account holder can create this kind of certificate.
2. Open **Keychain Access** › login › My Certificates and find
   "Developer ID Application: Your Name (TEAMID)".
3. Expand it to check there's a private key under it, then right-click ›
   **Export…** and save it as `.p12` with a strong password. That password
   is `MACOS_CERT_PASSWORD`.
4. The secret is the file converted to base64 text. The commands in
   [Adding the secrets to GitHub](#adding-the-secrets-to-github) do this for
   you.

### 2. `MACOS_SIGN_IDENTITY`

This is the certificate's full name. To print it, run:

```
security find-identity -v -p codesigning
```

Use the quoted part, for example
`Developer ID Application: Your Name (AB12CD34EF)`.

### 3. The notarization credentials

- `APPLE_ID`: the email address of your developer account.
- `APPLE_TEAM_ID`: the 10 characters in brackets in the identity above. It's
  also listed at developer.apple.com/account › Membership details.
- `APPLE_APP_PASSWORD`: an **app-specific password**. Create one at
  account.apple.com › Sign-In and Security › App-Specific Passwords. It
  looks like `abcd-efgh-ijkl-mnop`.

## Adding the secrets to GitHub

Either use the web page (repo › Settings › Secrets and variables › Actions ›
New repository secret), or the `gh` command line. Each `gh secret set`
command without a pipe prompts for the value, so nothing lands in your shell
history:

```
base64 -i ~/Desktop/cert.p12 | gh secret set MACOS_CERT_P12
gh secret set MACOS_CERT_PASSWORD
gh secret set MACOS_SIGN_IDENTITY
gh secret set APPLE_ID
gh secret set APPLE_TEAM_ID
gh secret set APPLE_APP_PASSWORD
```

Then **delete the exported `.p12` file**. It contains your private signing
key, and the copy in your keychain is enough.

Never commit these values or paste them into an issue, chat or log.

## What the workflow does with them

In the macOS job, when `MACOS_CERT_P12` is set, the "Sign and notarize" step:

1. Creates a temporary keychain on the runner and imports the certificate.
2. Signs `gocompare.app` with `codesign`, using the hardened runtime and a
   secure timestamp.
3. Zips the app and submits it with `xcrun notarytool submit … --wait`.
   This usually takes 1–10 minutes.
4. Staples the notarization ticket to the app with `xcrun stapler staple`.

The signed app is then zipped and attached to the draft release.

## Checking it worked

On the next tag, the macOS job's "Sign and notarize" step runs instead of
being skipped. To confirm, download the zip from the draft release, unzip
it, and run:

```
spctl -a -vv gocompare.app
```

It should say `accepted` and `source=Notarized Developer ID`.

## If something goes wrong

- **The step was skipped:** `MACOS_CERT_P12` isn't set, or isn't visible to
  the workflow. Check that it's a repository secret, not an environment
  secret.
- **`security import` fails:** the `.p12` password is wrong, or the base64
  text was cut short. Encode the file again with `base64 -i` and re-set the
  secret.
- **`codesign`: "no identity found":** `MACOS_SIGN_IDENTITY` doesn't match
  the certificate's name exactly, or the `.p12` was exported without its
  private key.
- **Notarization is "Invalid":** fetch Apple's log with
  `xcrun notarytool log <submission-id> --apple-id … --team-id … --password …`.
  The submission ID is in the job's output.
- **Notarization authentication fails:** the app-specific password was
  revoked or mistyped, or the Apple ID isn't a member of that team.

## Doing it later

You can add the secrets at any time. Then re-run the release workflow for an
existing tag, or push a new tag.
