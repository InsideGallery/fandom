# Notifications are written in-app synchronously, with optional inline SMTP email — no job queue

**Status:** accepted

Watchlist/proposal notifications ("your proposal was approved/rejected", "a page you watch changed") are delivered by
writing a row to a `notifications` collection **synchronously, in the same request** that approves/rejects a proposal or
publishes a watched page; the SPA reads unread notifications and shows an inbox/bell. When SMTP is configured, an email is
**also sent inline at that moment** (reusing/finishing the email sender path, cf. ACK-064); when SMTP is unset, in-app is
the only channel. We deliberately do **not** introduce a job queue or async worker.

## Why

The wiki is read-heavy with a handful of contributors, so notification volume is tiny and bursty at moderation time — a
synchronous write (and at most one synchronous email) adds negligible latency to an already-interactive moderator action.
A job queue is exactly the kind of always-on infrastructure the AIC rules out for a solo maintainer (consistent with the
"single binary, no NATS/microservices" decision). Sending email inline is unusual enough to record so nobody later
"fixes" it by adding a queue: at this scale, inline is correct.

## Consequences

If an inline email send fails or is slow, it must not fail the moderation action — email is best-effort (log + continue),
the in-app notification is the source of truth. This also resolves ACK-064 toward **finishing** (config-gated) the SMTP
sender rather than deleting it. Revisit only if notification volume or fan-out grows enough that inline sending visibly
slows moderator actions.
