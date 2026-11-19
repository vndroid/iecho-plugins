# Comment2SMTP

Send comment and reply notifications via SMTP. Plugin version 0.1.0, author [Pain](https://github.com/vndroid), suitable for iEcho 1.2.17 and above.

This is a new plugin based on iEcho's comment event protocol, referencing WordPress SMTP notification use cases; it does not load WordPress/PHP plugins.
Notification rules, HTML templates, and rate limiting implementations follow Comment2MailGun in this repository, while delivery transport is switched to SMTP, eliminating the need for a MailGun account.
Does not take over site-wide emails such as registration or password recovery. Introduces no additional third-party Go dependencies.

## Installation

```sh
plugins/build.sh comment2smtp
# amd64 example; use corresponding architecture package for arm64.
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2smtp-0.1.0-linux-amd64.tar.gz
```

After installation, it appears in "Console → Plugins", disabled by default. Once enabled, configure server, port, authentication, and sender; the plugin does not ship with any built-in email credentials.
See [Plugin Documentation](../../docs/PLUGINS.md) for publishing/downloading and installing standalone plugins. Packaging from source does not mean published to GitHub Releases.

## Configuration

- **Connection Method**: STARTTLS typically uses port 587, and implicit TLS typically uses port 465; port and method are configured separately without automatic guessing.
  Both require TLS 1.2 or higher, validate certificate and hostname, and do not downgrade to plaintext when the server lacks STARTTLS.
- **Server**: Enter only the hostname or IP address, without protocol, port, or path. Internal servers are allowed, but must use trusted certificates matching the hostname.
  When using an internal CA, the deployer must add the CA to the plugin runtime's trust store; no toggle is provided to bypass certificate verification.
- **Authentication**: Enabled by default, supporting PLAIN and LOGIN, sending credentials only after TLS is established. Trusted relays that do not require authentication can explicitly disable authentication, though TLS remains required.
  OAuth2, NTLM, POP-before-SMTP, or plaintext relays are not supported.
- **Password / App Password**: Secret fields are not echoed; leaving blank on save preserves the existing value. Leading and trailing whitespace is treated as part of the password and is not stripped.
  Disabling authentication does not delete stored passwords; uninstallation cleans up settings according to host system rules. Certain email providers require dedicated app passwords.
- **Sender**: Use an email address allowed by the server. Display names support UTF-8 characters; servers may impose additional sending domain, quota, and anti-spam policies.
- **Test Configuration**: Validates connection, TLS, authentication, and NOOP using unsaved form values; does not execute MAIL/RCPT/DATA and **does not send test emails**.
  Passing the test does not guarantee the server permits this sender to deliver to all recipients, nor does it guarantee delivery to the inbox.

## Notification Rules

- New comments notify the blogger based on the "Approved / Pending / Spam" switches, defaulting to the first two; when the recipient is empty, the post author's account email is used.
- Reply notifications are sent to the original commenter only when both the reply and the original comment have been approved. Unapproved or spam comment email addresses do not receive reply notifications.
- Post author identity is determined by logged-in accounts; visitors cannot impersonate the author by entering the author's email address. Replying to oneself does not notify by default, but can be enabled.
- Trackbacks/Pingbacks are not sent; post content, nicknames, etc., are escaped before insertion into HTML templates, and variables are replaced once.
- Subject lines support `{site}` and `{title}`. Emails include both UTF-8 plain text and HTML parts, with subject lines and display names encoded via MIME.
- Does not query third-party services like Hitokoto for additional content, nor does it load external template scripts.

## Delivery, Deduplication, and Limits

Events retry up to 4 times per background task rules, with intervals of 1, 5, and 30 minutes. SMTP 4xx and connection errors retry; 5xx explicit rejections are marked as failures.
Certificate validation failures, missing STARTTLS, or unsupported authentication mechanisms also result in explicit failures. Errors display stage and status code, without echoing raw SMTP responses or passwords.
Individual SMTP operations timeout after 15 seconds; canceling an event closes the connection. Once the server accepts DATA, a lost QUIT response does not trigger duplicate delivery.
SMTP acceptance does not guarantee final inbox arrival; if DATA confirmation is lost or a crash occurs after successful send before deduplication records are written to disk, duplicates may still occur; exactly-once delivery cannot be guaranteed.

Receipts are kept in the plugin's `.data/comment2smtp/sent.json`, deduplicated by site, delivery ID, notification category, and email address, retained for at least 7 days.
If visitor email temporarily fails after author email succeeds, retries only dispatch the pending portion. Concurrent deliveries for the same event are serialized for deduplication checks.
Startup fails if the data directory is unreadable or receipts are corrupted; receipts are not silently discarded. Plugin data should not be manually wiped, or historical retries might resend.

Limits are calculated based on this plugin's successful delivery records, defaulting to: 600-second interval between visitor reply notifications to the same email, 200 emails per hour site-wide, and 20 visitor notifications per hour from the same source.
Exceeding limits is marked as skipped and will not automatically re-send. Quotas are not shared with Comment2MailGun.
When both SMTP and MailGun are enabled, both channels deliver independently. If switching providers, disable the previous channel to avoid sending duplicate notifications.
