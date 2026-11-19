# Comment2MailGun

Send comment notifications via MailGun: notify the author of new comments, and notify the commenter when their comment receives a reply.

- Plugin id: `comment2mailgun`, version 1.0.1, author [Pain](https://github.com/vndroid)
- Original: <https://github.com/vndroid/Comment2MailGun>
- Converted from a built-in feature to a standalone plugin starting in 1.2.14. Settings and active state automatically migrate to the plugin upon upgrade, operating as expected once the plugin package is installed.

## Notes

Retains the original author and visitor HTML templates and title variables `{site}` and `{title}`. When a new comment (public comment, XML-RPC new comment, or admin reply) is submitted, the backend enqueues the `comment_submitted` event into the background task queue alongside the comment, then hands it over to the plugin for delivery. Visitors do not have to wait for delivery, and retries occur automatically when MailGun or the plugin service is temporarily unavailable. The plugin tracks sent emails by site and delivery ID, skipping previously recorded recipients during retries.
If a failure occurs after successful dispatch but before records are written to disk, messages might still be resent; exactly-once delivery is not guaranteed.

- **Author Notification**: Determined by three switches: "Approved / Pending / Spam", defaulting to the first two. Recipient is the configured email, falling back to the post author's account email if blank. Only comments posted while authenticated as the post author count as author comments; visitors entering the author's email cannot suppress notifications.
- **Visitor Notification**: When a comment is replied to, the reply is approved, and the original comment was also approved, the original commenter is notified. Email addresses from pending or spam comments have not been verified and will not receive emails. Self-replies do not notify by default, but can be enabled in settings.
- **Rate Limiting**: Three limits that required Redis in the original version are always enforced here, calculated based on the past day's delivery records in the plugin data directory (`/plugins/.data/comment2mailgun/sent.json`; deduplication records are retained for at least 7 days, rate limits calculated over the past 24 hours): reply notification interval for the same email (default 600s), site-wide hourly cap (default 200 emails), and hourly visitor notification cap for the same source (default 20 emails; by user account for logged-in users, by IP for visitors). Emails exceeding limits are marked as skipped.
- The "Hitokoto" snippet attached to the visitor template is fetched from hitokoto.cn (5s timeout), falling back to empty on failure. Template variables are replaced in a single pass; entering `{mail}` in nicknames will not leak other fields. Times are displayed in the site's configured time zone.

As in the original version, saving settings validates only email and domain formats (plugin's `validate_settings`) without connecting to MailGun. API keys are displayed in plain text for easy verification. To verify whether a key is valid, click "Test Configuration" (plugin's `test_settings`) on the settings page: using unsaved form values, a test email is attempted in MailGun test mode (`o:testmode`) to the recipient email (or sender email if empty). MailGun processes the request normally without actual delivery; results appear on the form, and MailGun rejections explain whether the issue relates to API key, domain, or account region. "Account Region" defaults to US (`api.mailgun.net`) and can be changed to EU (`api.eu.mailgun.net`). Leading and trailing whitespace is stripped from keys, domains, and emails before use.

When keys, domains, or senders are unconfigured, an orange banner appears at the top of the admin panel. Rejections by MailGun (HTTP 400/401/403/404) are immediately marked as failures, while other errors retry according to background task rules. Failed events are displayed by the backend in a red banner for 24 hours.

## Installation

```bash
plugins/build.sh comment2mailgun
docker compose exec -T plugins iecho-plugin install < plugins/dist/comment2mailgun-1.0.1-linux-amd64.tar.gz
```

See `docs/PLUGINS.md` for protocols and deployment instructions.
