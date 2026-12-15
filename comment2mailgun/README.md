# Comment2MailGun: Email Notifications

Dispatches email notifications via the Mailgun API: notifies authors of incoming comments and alerts commenters when their remarks receive replies.

- **Plugin ID**: `comment2mailgun` (Version 1.1.0)
- **Author**: [Pain](https://github.com/vndroid)
- **Upstream**: <https://github.com/vndroid/Comment2MailGun>

---

## 1. Delivery Architecture & Notifications

When a new comment (public submission, XML-RPC comment, or admin reply) is committed, the backend registers a `comment_submitted` event in the background task queue, delegating delivery to the plugin daemon asynchronously. Visitors never experience submission latency.

- **Author Notifications**: Triggered according to comment status switches ("Approved / Pending / Spam", defaulting to the first two). Delivers to the configured recipient email, falling back to the post author's account email. Authenticated author comments never trigger self-notifications.
- **Visitor Reply Notifications**: When a reply is approved and the parent comment is also in approved status, the original commenter is notified. Unapproved or quarantined email addresses are never messaged. A held reply also notifies when it is approved later (once).
- **Comment Edit Notifications** (off by default): When an approved comment's text is edited in the admin console or over XML-RPC, its author receives the text before and after the change. Edits to only the name, email, URL or date, and edits by the commenter themselves, send nothing; one address gets at most one edit notice per notification interval.
- **Deduplication**: Delivery receipts are recorded under `/plugins/.data/comment2mailgun/sent.json` (retained for 7 days), preventing duplicate dispatches during transient worker retries.

---

## 2. Server-Side Rate Limiting

Enforces persistent throttling calculated over rolling 24-hour delivery windows:
1. **Per-Recipient Interval**: Minimum delay between consecutive reply notices to the same email address (default: 600s).
2. **Global Hourly Cap**: Sitewide dispatch ceiling (default: 200 emails/hour).
3. **Per-Source Hourly Cap**: Dispatch ceiling per source IP or authenticated user (default: 20 emails/hour).

---

## 3. Configuration & Validation

Configure under **Console → Plugins → Comment2MailGun**:
- **Test Configuration**: Verifies API credentials by triggering a test message in Mailgun test mode (`o:testmode`), validating regional routing (`api.mailgun.net` vs `api.eu.mailgun.net`) without sending billable emails.
- **Admin Languages**: The settings page, the checks on saving, the test result and the setup banner follow the admin console's language: Simplified Chinese, Singapore Simplified Chinese, or Hong Kong or Taiwan Traditional Chinese (translations in `locales/`; needs the iEcho version after 2.3.0, older ones show Simplified Chinese).
- **Subject Variables**: Subjects take `{site}`, `{title}` and `{action}`. The visitor subject serves both reply and edit notices, with `{action}` as 回复 or 修改; in the owner subject `{action}` is 新评论. Commenter nicknames are safely escaped. Includes optional Hitokoto quote integration (5s timeout).
- **Email Languages**: Templates come in Simplified Chinese, Singapore Simplified Chinese, Hong Kong and Taiwan Traditional Chinese (`templates/<language>/`). Reply and edit notices go out in the browser language the recipient wrote their comment in (iEcho 2.3.0+); when that language is unsupported (English included, for now) or unknown, they use Singapore Simplified Chinese. The owner's notice uses the "博主邮件语言" setting. Subjects left at their defaults are translated; a subject the site has changed is used in every language, with `{action}` translated.

---

## 4. Build & Installation

```bash
# Compile plugin package
./build.sh comment2mailgun

# Install into running plugins container
docker compose exec -T plugins iecho-plugin install < dist/comment2mailgun-1.1.0-linux-amd64.tar.gz
```
