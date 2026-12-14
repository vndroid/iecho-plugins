# Comment2SMTP: SMTP Email Notifications

Dispatches comment and reply email notifications via standard SMTP, eliminating dependencies on third-party cloud transactional email providers.

- **Plugin ID**: `comment2smtp` (Version 0.1.1)
- **Author**: [Pain](https://github.com/vndroid)
- **Compatibility**: iEcho 1.2.17+

---

## 1. SMTP Transport & Security

- **Encryption**: Supports **STARTTLS** (typically port 587) and **Implicit TLS** (typically port 465). Both require TLS 1.2+ and enforce strict certificate hostname verification without downgrade.
- **Authentication**: Supports PLAIN and LOGIN mechanisms over encrypted TLS channels. Trusted relay servers can disable authentication while maintaining mandatory TLS.
- **Credential Safety**: SMTP passwords use masked secret inputs in the administration console, preserved across saves.
- **Connection Diagnostics**: The "Test Configuration" button validates TLS handshakes, authentication challenges, and NOOP commands without dispatching test emails or executing `DATA`.

---

## 2. Notification Rules & Delivery Safeguards

- **Author Alerts**: Controlled by "Approved / Pending / Spam" switches (defaulting to the first two). Delivers to the designated recipient or the post author's account email.
- **Visitor Reply Alerts**: Sent only when both the reply and the parent comment are approved. Unapproved or spam addresses are never messaged. A held reply also notifies when it is approved later (once).
- **Deduplication**: Receipts are persisted under `/plugins/.data/comment2smtp/sent.json` (retained for 7 days) and indexed by site, delivery ID, category, and recipient address.
- **Fault Recovery**: Transient network anomalies and SMTP 4xx errors retry up to 4 times (1, 5, and 30-minute intervals). Permanent 5xx errors are marked as explicit failures without retries.

---

## 3. Build & Installation

```bash
# Compile binary package
./build.sh comment2smtp

# Install into running plugins container
docker compose exec -T plugins iecho-plugin install < dist/comment2smtp-0.1.2-linux-amd64.tar.gz
```
