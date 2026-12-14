# Changelog

## v0.1.3 - *2026-12-13*

* (Fixed) A reply held for moderation now notifies the person replied to once it is approved in the admin console; before, nobody was told. Needs iEcho 2.2.3 or later;

## v0.1.2 - *2026-12-10*

* (Note) Now released from the iecho-plugins repository and built with Go 1.27; the build and install paths in the README follow the new layout;

## v0.1.1 - *2026-11-20*

* (Added) Plugin names and descriptions now also come in Hong Kong and Taiwan Traditional Chinese and Singapore Simplified Chinese; the admin list and the install preview show them when the admin uses one of those languages;
* (Improvement) Changed the description in the admin "Plugins" list to summarize first, followed by details, shortened to fit typical desktop viewport widths: Email notification plugin sending comment and reply alerts via SMTP;

## v0.1.0 - *2026-10-29*

* (New) Independently send new comment and reply notifications via SMTP, supporting STARTTLS, implicit TLS, PLAIN/LOGIN authentication, and MIME-encoded emails;
* (New) Configuration test verifies TLS connection and authentication without sending emails; passwords use masked secret fields;
* (Improvement) Retained comment status and recipient filtering, notification rate limiting, and per-recipient persistent deduplication, with retries on transient errors and failure reporting on explicit rejections;
