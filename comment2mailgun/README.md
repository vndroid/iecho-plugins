# Comment2MailGun: Email Notifications

Dispatches email notifications via the Mailgun API: notifies authors of incoming comments and alerts commenters when their remarks receive replies.

- **Plugin ID**: `comment2mailgun` (Version 1.0.4)
- **Author**: [Pain](https://github.com/vndroid)
- **Upstream**: <https://github.com/vndroid/Comment2MailGun>

---

## 1. Delivery Architecture & Notifications

When a new comment (public submission, XML-RPC comment, or admin reply) is committed, the backend registers a `comment_submitted` event in the background task queue, delegating delivery to the plugin daemon asynchronously. Visitors never experience submission latency.

- **Author Notifications**: Triggered according to comment status switches ("Approved / Pending / Spam", defaulting to the first two). Delivers to the configured recipient email, falling back to the post author's account email. Authenticated author comments never trigger self-notifications.
- **Visitor Reply Notifications**: When a reply is approved and the parent comment is also in approved status, the original commenter is notified. Unapproved or quarantined email addresses are never messaged. A held reply also notifies when it is approved later (once).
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
- **Template Variables**: Supports `{site}` and `{title}` in subject lines. Commenter nicknames are safely escaped. Includes optional Hitokoto quote integration (5s timeout).

---

## 4. Build & Installation

```bash
# Compile plugin package
./build.sh comment2mailgun

# Install into running plugins container
docker compose exec -T plugins iecho-plugin install < dist/comment2mailgun-1.0.4-linux-amd64.tar.gz
```
