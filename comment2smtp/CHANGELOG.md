# Changelog

## Unreleased

* (Improvement) Changed the description in the admin "Plugins" list to summarize first, followed by details, shortened to fit typical desktop viewport widths: Email notification plugin sending comment and reply alerts via SMTP;

## v0.1.0 - *2026-10-29*

* (New) Independently send new comment and reply notifications via SMTP, supporting STARTTLS, implicit TLS, PLAIN/LOGIN authentication, and MIME-encoded emails;
* (New) Configuration test verifies TLS connection and authentication without sending emails; passwords use masked secret fields;
* (Improvement) Retained comment status and recipient filtering, notification rate limiting, and per-recipient persistent deduplication, with retries on transient errors and failure reporting on explicit rejections;
