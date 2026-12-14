# Changelog

## v1.0.4 - *2026-12-13*

* (Fixed) A reply held for moderation now notifies the person replied to once it is approved in the admin console; before, nobody was told. Needs iEcho 2.2.3 or later;

## v1.0.3 - *2026-12-10*

* (Note) Now released from the iecho-plugins repository and built with Go 1.27; the build and install paths in the README follow the new layout;

## v1.0.2 - *2026-11-20*

* (Added) Plugin names and descriptions now also come in Hong Kong and Taiwan Traditional Chinese and Singapore Simplified Chinese; the admin list and the install preview show them when the admin uses one of those languages;
* (Improvement) Changed the description in the admin "Plugins" list to summarize first, followed by details, shortened to fit typical desktop viewport widths: Email notification plugin sending comment and reply alerts via MailGun;

## v1.0.1 - *2026-10-29*

* (Note) Standardized author to Pain, with author link pointing to GitHub profile;

## v1.0.0 - *2026-10-27*

* (New) First standalone release: sends comment notifications via MailGun, alerting the author of new comments and commenters of replies; retains original author and visitor HTML templates, controls alert scope via comment status toggles, automatically retries on delivery failures without duplicate dispatches, and throttles reply notification intervals for the same email address as well as hourly sending volumes site-wide and per source;
* (Note) Converted from a built-in feature to a standalone plugin starting in iEcho 1.2.14; configuration and active state migrate automatically upon upgrade, operating normally once the plugin package is installed;
