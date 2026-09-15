# Groundwire SMS Sender / SMS Fetcher

This implements the HTTP messaging path for iPhone Groundwire 25.3.101 with
Custom SMS Sender and SMS Fetcher settings. It does not require a SIP MESSAGE
dialplan or changes to the existing Asterisk voice configuration.

## Current behavior

- POST `/api/groundwire/send` submits text through the configured AT device and
  records the canonical synchronization ID in the existing SMS center. A successful response
  means modem submission succeeded, not confirmed recipient delivery.
- POST `/api/groundwire/fetch` exports incoming history and successfully submitted
  outgoing history (including web-originated SMS) for the account's bound IMSI.
- Clients authenticate with an independent random SMS token. Their SIP or web
  administrator password is not required. Requests cannot choose a different SIM.
- Only HTTPS is accepted. Credentials and all parameters must be in the POST
  body; query strings and GET are rejected. Message bodies are capped at 16 KiB,
  text at 1000 Unicode characters, and recipients must be numeric (optional `+`).
- Requests are limited by source IP (300/minute, burst 120) and outgoing account
  (10/minute, burst 5). Groundwire paths are excluded from Gin access logging so
  even mistakenly supplied credentials in a query string are not logged.
- A durable send job prevents duplicate submission when the same `request_id`
  or disposition notification ID is retried, including across server restarts.
  Reusing an ID for changed content returns 409. Without an ID, identical account,
  recipient and body within 60 seconds reuse the previous request. This also
  suppresses intentional identical messages within that interval.
- A modem error or crash can leave delivery uncertain. Such jobs are not retried
  automatically. Failure history is retained; Fetch never exports failed or
  uncertain submissions as successful outgoing messages.
- Fetch is read-only: it does not mark messages read. The SMS center now stores
  read status on the server instead of only in browser local storage. IDs are durable synchronization event IDs,
  and `last_id` / `last_sent_id` are independent numeric cursors. Each response
  contains up to 200 records per direction; later fetches continue from its IDs.
  Event insertion time is used as `sending_date` to avoid backdated modem
  timestamps disturbing incremental import. The web retains the original SMS
  timestamp. IDs returned from Send must not be used to advance the Fetch cursor.
- XML is returned by default, JSON if Accept includes application/json. Add
  `format=legacy` to the POST body for `unread_smss` / `read_smss` instead of the
  modern `received_smss` format.

## Deployment

Keep prior binaries and data intact. Build this source snapshot into a new path,
stop the single existing VoHive instance, copy its current config and data to a
new private release directory, and change systemd using a new drop-in. Do not run
a second instance against the modem or original live database. Roll back by
disabling only the new drop-in and restoring the prior service selection.

Environment:

```
VOHIVE_GROUNDWIRE_CONFIG=/private/release/config/groundwire.json
VOHIVE_GROUNDWIRE_TLS_ADDR=:7576
VOHIVE_GROUNDWIRE_TLS_CERT=/existing/renewed/fullchain.cer
VOHIVE_GROUNDWIRE_TLS_KEY=/existing/renewed/domain.key
```

The configuration must be mode 0600 and contain:

```json
{
  "public_url": "https://your-domain:7576",
  "accounts": [{
    "username": "1001",
    "token": "REPLACE_WITH_A_RANDOM_256_BIT_TOKEN",
    "device_id": "YOUR_VOHIVE_DEVICE_ID",
    "imsi": "YOUR_BOUND_SIM_IMSI",
    "enabled": true
  }]
}
```

TLS certificates are reloaded on each handshake to pick up existing renewal.
The original HTTP UI port is retained. The new HTTPS listener also serves the
existing UI and `/groundwire-setup`. Setup requires administrator authentication
before exposing copyable Sender/Fetcher URLs and POST templates. Its output
contains the SMS token and must not be shared publicly. Rotate the token in the
private config and restart the service to revoke access.

On iPhone: account advanced settings → enable SIMPLE and preferably Delivery
Notifications → Web Services → copy the URL and POST content for Custom SMS
Sender and SMS Fetcher. Set the request content type to
`application/x-www-form-urlencoded`. Templates use Acrobits substitutions; do
not replace the `%...%` expressions manually. Open the app to trigger fetching.

## Limits requiring separate work or device verification

- AT SMS is supported in this release; an account whose device is in VoWiFi/IMS
  mode is rejected rather than creating conflicting IMS history records.
- Fetch is foreground/history synchronization. No HTTP push registration or
  background notification integration is implemented, so locked-screen delivery
  must not be assumed.
- Read and delete operations are captured transactionally in `sms_sync_events`.
  Groundwire disposition and local-delete payloads update the shared SMS center;
  web reads, individual deletes and bulk deletes generate events for subsequent
  Fetch requests. Tombstones retain IDs but not SMS bodies, and deletion retries
  are harmless. Entire remote batches are authorized before any mutation.
- Read notifications are generated only for incoming messages. Local display is
  never reported as delivery to the remote carrier recipient. Delete scope must
  be `here`; `everywhere` and attachment deletion are rejected.
- Client-side read and deletion behavior still requires iPhone validation. Enable
  receipt notifications and `msgLocalDeleteSupported` in the account settings;
  `msgRemoteDeleteSupported` must remain disabled. Merely filling in Sender and
  Fetcher may not enable these additional client features. No supported import
  method for hidden settings in this exact retail version is assumed.
- Device settings and carrier behavior still require real iPhone testing.
  Automated tests use simulated senders and temporary databases; they send no
  SMS. A live send test needs a user-specified recipient and message.

## Sources

- https://faq.acrobits.net/setting-groundwire-sms-web-service
- https://doc.acrobits.net/api/client/send_message/
- https://doc.acrobits.net/api/client/fetch_messages/
- https://doc.acrobits.net/api/client/delete_message/
- https://doc.acrobits.net/api/client/messaging/disposition_notification/
