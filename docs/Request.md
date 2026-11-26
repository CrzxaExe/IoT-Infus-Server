# WebSocket Request Body Reference

This document describes every message a client can send to the WebSocket endpoint. All messages are JSON text frames sent to `ws://<host>:<WEBSOCKET_PORT>/ws` after a successful upgrade.

Related documents: [`Docs.md`](./Docs.md) (features and technical reference), [`Implementation.md`](./Implementation.md) (design decisions).

## 1. Common envelope

Every client message is decoded into the following shape:

| Field | Type | Required | Description |
|---|---|---|---|
| `action` | string | yes for new clients | One of `subscribe`, `unsubscribe`, `publish`. Messages without `action` are treated as the legacy format (see section 6). |
| `requestId` | string | no | Client-chosen identifier. The server echoes it in the ACK so requests can be correlated. |
| `labels` | string[] | for subscribe/unsubscribe | Labels to add or remove. Wildcards `+` and `#` are allowed here. |
| `label` | string | for publish | A single **concrete** label. Wildcards are rejected. |
| `replay` | boolean | no, subscribe only | Defaults to `true`. Set to `false` to skip the database snapshot. |
| `data` | object | for publish | The payload to publish. It must be a JSON object, not an array or primitive. |

Unused fields are ignored. For example, a `publish` message does not need `labels`.

## 2. Subscribe

```json
{
  "action": "subscribe",
  "requestId": "r1",
  "labels": ["data/+", "ack/#"],
  "replay": true
}
```

Rules:

- `labels` may contain multiple entries; a single connection can hold many subscriptions.
- Valid label form: `<category>[/<deviceId>]`, where category is `data`, `ack`, `command`, or `error`.
- `+` matches one segment; `#` matches the remaining segments and must be last. `#` alone subscribes to everything.
- Wildcard semantics follow MQTT: subscribing to `data` does not receive `data/test-001`; use `data/#` or `data/+`.
- Invalid labels are silently skipped. If no label remains, the server replies with `type: "error"`.
- With `replay` omitted or `true`, the ACK carries a snapshot of the latest 30 documents per label.

Expected ACK:

```json
{
  "type": "subscribed",
  "requestId": "r1",
  "labels": ["data/+", "ack/#"],
  "data": {
    "data/+": [ /* latest data documents */ ],
    "ack/#": [ /* latest command documents */ ]
  }
}
```

## 3. Unsubscribe

```json
{
  "action": "unsubscribe",
  "requestId": "r2",
  "labels": ["data/+"]
}
```

Only the listed patterns are removed; other subscriptions on the same connection remain active. Invalid labels are skipped, and an empty result produces an `error` ACK.

Expected ACK:

```json
{ "type": "unsubscribed", "requestId": "r2", "labels": ["data/+"] }
```

## 4. Publish

```json
{
  "action": "publish",
  "requestId": "r3",
  "label": "command/test-001",
  "data": {
    "type": "set",
    "deviceId": "test-001",
    "data": { "servoAngle": 90 }
  }
}
```

Rules:

- `label` must be concrete: no `+` or `#`, known category, at most `category/deviceId`.
- `data` must be present and must be a JSON object. The server injects the internal `__origin` marker before forwarding to MQTT; non-object payloads are rejected.
- The server writes the payload to MongoDB, publishes it to `medical/infusion/<label>`, emits an event to subscribers of that label (including the publisher if subscribed), then replies with an ACK.
- Publishing to `error` or `notify` is special: the event is broadcast to every connected client without requiring a subscription.
- Fields such as `_id`, `timestamp`, and `isSuccess` are set by the server and should not be relied on from the request.

Expected ACK on success:

```json
{ "type": "published", "requestId": "r3", "label": "command/test-001" }
```

Expected ACK on failure:

```json
{ "type": "error", "requestId": "r3", "message": "invalid label: data/+" }
```

## 5. Payload schema by label category

The `data` field of a publish must match the model for the chosen category.

### 5.1 `data`

```json
{
  "deviceId": "test-001",
  "patientId": "pat-001-001",
  "roomId": "room-001",
  "data": {
    "tpm": 30.4,
    "infusType": "nacl",
    "percent": 90.5,
    "servoAngle": 90,
    "volume": 5000
  }
}
```

Stored in the `data` collection. `timestamp` is added by the server.

### 5.2 `ack`

```json
{
  "deviceId": "test-001",
  "commandId": "6b0325dc4c54dd8e54043d2f"
}
```

`commandId` must be the 24-character hex `_id` of an existing command. The server marks that command as successful and emits `type: "acknowledgement"`.

### 5.3 `command`

```json
{
  "type": "set",
  "deviceId": "test-001",
  "data": { "servoAngle": 90 }
}
```

`type` is normally `set` or `reset`. `data` is free-form. `_id`, `timestamp`, and `isSuccess` are assigned by the server. Stored in the `command` collection and forwarded to the broker.

### 5.4 `error`

```json
{
  "deviceId": "test-001",
  "error": "Servo not responding",
  "isFixed": false
}
```

Stored in the `error` collection and emitted as `type: "deviceError"`. `timestamp` is added by the server.

### 5.5 `notify`

```json
{
  "deviceId": "test-001",
  "patientId": "pat-001-001",
  "roomId": "room-001",
  "level": "warning",
  "message": "Infusion bag is almost empty",
  "isResolved": false
}
```

`level` is optional and may be `low`, `mid`, `warning`, or `critical`; other values are accepted. If omitted, the server stores `low`. `isResolved` is optional and defaults to `false`; set it to `true` when the issue has been fixed. `isRead` and `timestamp` are added by the server. Stored in the `notify` collection and emitted as `type: "notification"`.

> Both `error` and `notify` are critical categories: their events are delivered to **all** connected WebSocket clients, even clients that never sent a `subscribe` message.
>
> On connect, the server also sends a `notificationSnapshot` event containing every notification whose `isResolved` is not `true`. No subscription is needed.

## 6. Legacy format (deprecated)

A message with no `action` is inspected for `type: "set"`:

```json
{
  "type": "set",
  "deviceId": "test-001",
  "data": { "servoAngle": 90 }
}
```

It is handled as a publish to `command/test-001`, or to `command` when `deviceId` is empty. New clients should use the explicit `action: "publish"` form.

## 7. Server message types (quick reference)

| `type` | Meaning |
|---|---|
| `subscribed` | Subscribe accepted; may include the `data` snapshot. |
| `unsubscribed` | Unsubscribe accepted. |
| `published` | Publish stored and forwarded. |
| `error` | Control error; see `message`. |
| `data` | Incoming infusion data event. |
| `acknowledgement` | A command was acknowledged. |
| `command` | A command was stored. |
| `deviceError` | A device error was reported (broadcast to all clients). |
| `notification` | A warning notification was reported (broadcast to all clients). |
| `notificationSnapshot` | Sent once right after connect; `data` is an array of unresolved notifications. |

## 8. Validation summary

| Condition | Result |
|---|---|
| Malformed JSON | `type: "error"`, no requestId |
| Unknown `action` | `type: "error"` |
| No valid subscribe/unsubscribe labels | `type: "error"` |
| Publish label with wildcard or unknown category | `type: "error"` |
| Publish `data` missing or not an object | `type: "error"` |
| Database or MQTT failure during publish | `type: "error"` with the failure message |
