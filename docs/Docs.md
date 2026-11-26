# Application Documentation — Infus Monitoring Server

This document describes the features and technical details of the application after the label-based pub/sub implementation for WebSocket. For background and design decisions, see [`Implementation.md`](./Implementation.md).

## 1. Overview

Infus Monitoring Server is a Go server that bridges:

- **IoT infusion devices** communicating over MQTT,
- **Client applications / dashboards** connected over WebSocket,
- **MongoDB** as the store for monitoring data and commands.

The server receives device data from an MQTT broker, stores it, and forwards it only to WebSocket clients interested in a specific label. Conversely, WebSocket clients can send commands that are persisted to MongoDB and forwarded to the MQTT broker.

## 2. Features

### 2.1 Main features

| Feature | Description |
|---|---|
| Subscribe per label | A client chooses one or more labels and only receives messages for those labels. |
| Multiple labels | A single connection can subscribe to many labels at once. |
| Unsubscribe | A client can stop receiving a label without disconnecting. |
| MQTT wildcards | `+` matches one segment, `#` matches the remaining segments. |
| Publish per label | A client sends a payload to a label; the server stores it and forwards it to MQTT. |
| Control ACKs | Every subscribe/unsubscribe/publish is answered with the same `requestId`. |
| Subscription-scoped snapshot | On subscribe, the server sends the last 30 documents per label (can be disabled). |
| REST history endpoint | `GET /history` reads older documents with cursor-based pagination. |
| Critical broadcast | `error` and `notify` messages are delivered to every connected client without requiring a subscription. |
| Notification backlog | On connect, a client immediately receives all notifications that are not yet resolved. |
| Fan-out to publisher | A publisher that is subscribed to its own label also receives the message. |
| Backward compatibility | `{"type":"set"}` is still accepted as a deprecated alias for a `command` publish. |
| Per-client writer | A slow client cannot block MQTT message ingestion. |

### 2.2 Label categories

| Category | Main direction | DB collection | Description |
|---|---|---|---|
| `data` | device → server | `data` | Infusion sensor readings (`InfusPayload`). |
| `ack` | device → server | `command` (update) | Device confirmation of a command. |
| `command` | server → device | `command` (insert) | Control commands (`Command`). |
| `error` | device / client → server | `error` | Device error reports (`ErrorMessage`). **Broadcast to all clients.** |
| `notify` | device / client → server | `notify` | Warning notifications (`Notification`) with `low`/`mid`/`warning`/`critical` levels and an `isResolved` flag. **Broadcast to all clients.** |

All of the above categories can be published by a WebSocket client. `error` and `notify` are treated as critical: they are stored in MongoDB and pushed to every connected WebSocket client, even clients with no subscriptions.

### 2.3 Label examples

| Label | Meaning |
|---|---|
| `data` | Data messages without a deviceId. |
| `data/test-001` | Data from device `test-001`. |
| `data/+` | Data from any device (exactly one segment). |
| `ack/#` | All acknowledgements. |
| `command` | All top-level commands. |
| `#` | Everything under the `medical/infusion/` prefix. |

> **Note:** wildcard semantics follow MQTT. Subscribing to `data` does not receive `data/test-001`; use `data/#` or `data/+`.

## 3. Technical architecture

### 3.1 Components

```
main.go
 ├── config.LoadConfig()          → configuration from .env
 ├── config.ConnectDatabase()     → MongoDB client
 ├── config.CreateHub()           → in-memory WS router
 ├── service.NewDispatcher()      → shared data pipeline
 ├── config.CreateClient()        → MQTT client + inbound handler
 └── handler.ServeWS()            → /ws endpoint
```

| Package / file | Responsibility |
|---|---|
| `src/config/websocket.go` | `Hub`: client registry, `label → client` and `client → label` indexes, fan-out, per-client writer. |
| `src/service/dispatcher.go` | Parse payloads, apply business rules, write to DB, publish to MQTT, build events, fetch snapshots. |
| `src/config/mqtt.go` | Broker connection, wildcard subscription, topic → label mapping, echo filtering. |
| `src/handler/websocket_handler.go` | Connection upgrade, message reading, control vs legacy message detection, ACKs. |
| `src/utils/label.go` | Label validation, wildcard matching, label ↔ topic conversion, origin marker. |
| `src/models/` | MQTT payload, command, and WebSocket message definitions. |
| `src/constants/` | Topic prefix, label categories, marker constants. |

### 3.2 Inbound flow (MQTT → WS)

1. A device publishes to `medical/infusion/<label>`.
2. The server is subscribed to `medical/infusion/#`.
3. If the payload carries the `__origin: "websocket"` marker, it is ignored (it is an echo of a server publish).
4. The topic is converted to a label by removing the prefix.
5. The dispatcher processes the category: parse → write/update DB → build event.
6. The hub finds all subscription patterns matching the label and sends the event to those clients. For `error` and `notify`, the hub instead uses `BroadcastAll`, so every connected client receives the event regardless of subscriptions.

### 3.3 Outbound flow (WS → MQTT)

1. A client sends `{action:"publish", label:"...", data:{...}}`.
2. The handler validates the label (concrete, known category).
3. The dispatcher processes the payload, writes to MongoDB, then publishes to `medical/infusion/<label>` with the origin marker.
4. The dispatcher emits an event to subscribers of the label (including the publisher).
5. The handler replies with `{type:"published", requestId:"..."}`.

### 3.4 Echo handling

The server subscribes to the same wildcard prefix it publishes to. To avoid duplicates:

- WebSocket publishes inject `"__origin": "websocket"` into the JSON payload.
- The MQTT handler detects the marker and does not process the message again.

Non-object payloads are rejected on publish because the marker cannot be injected.

### 3.5 Concurrency

- `Hub` protects its label/client maps with `sync.RWMutex`.
- Every client has a writer goroutine and a buffered channel (64 messages).
- Sends to the channel are non-blocking; a full buffer drops the message and logs a warning.
- Clients receive a ping every 30 seconds; a failed write terminates the writer and closes the connection.

## 4. Configuration

Copy `.env.example` to `.env`:

| Variable | Default | Description |
|---|---|---|
| `BROKER_URI` | `localhost` | MQTT broker host. |
| `BROKER_PORT` | `1883` | MQTT broker port. |
| `CLIENT_NAME` | `Infus Server` | MQTT client ID used by the server. |
| `MONGO_URI` | required | MongoDB connection string; startup panics if empty. |
| `WEBSOCKET_PORT` | `8080` | HTTP/WebSocket port. |

## 5. Running the application

```bash
go mod download
go run .
```

WebSocket endpoint: `ws://<host>:<WEBSOCKET_PORT>/ws`

Verification:

```bash
go build ./...
go test ./...
go vet ./...
```

## 6. WebSocket protocol reference

### 6.1 Subscribe

Request:

```json
{
  "action": "subscribe",
  "requestId": "r1",
  "labels": ["data/+", "ack/#"],
  "replay": true
}
```

Reply:

```json
{
  "type": "subscribed",
  "requestId": "r1",
  "labels": ["data/+", "ack/#"],
  "data": {
    "data/+": [ /* latest 30 data documents */ ],
    "ack/#": [ /* latest 30 command documents */ ]
  }
}
```

Invalid labels are ignored. If every label is invalid, the server replies with `type: "error"`. Set `replay: false` to skip the snapshot.

### 6.2 Unsubscribe

```json
{ "action": "unsubscribe", "requestId": "r2", "labels": ["data/+"] }
```

```json
{ "type": "unsubscribed", "requestId": "r2", "labels": ["data/+"] }
```

### 6.3 Publish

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

Success reply:

```json
{ "type": "published", "requestId": "r3", "label": "command/test-001" }
```

Failure reply:

```json
{ "type": "error", "requestId": "r3", "message": "invalid label: data/+" }
```

### 6.4 Legacy format (deprecated)

```json
{
  "type": "set",
  "deviceId": "test-001",
  "data": { "servoAngle": 90 }
}
```

It is handled like a publish to `command/test-001` (or `command` when `deviceId` is empty). New clients should use `action: "publish"`.

### 6.5 Events received by clients

| `type` | Category | `data` content |
|---|---|---|
| `data` | `data` | `InfusPayload` |
| `acknowledgement` | `ack` | `Command` after being marked successful |
| `command` | `command` | Newly stored `Command` |
| `deviceError` | `error` | `ErrorMessage` — delivered to all clients |
| `notification` | `notify` | `Notification` — delivered to all clients |
| `notificationSnapshot` | `notify` | Array of unresolved `Notification` documents, sent once right after connect |

`deviceError` and `notification` bypass subscription filtering on purpose. Clients receive them even if they never sent a `subscribe` message.

### 6.6 Connect-time notification snapshot

Immediately after the WebSocket upgrade, the server queries `notify` for documents whose `isResolved` is not `true` and sends them directly to the new connection:

```json
{
  "type": "notificationSnapshot",
  "data": [
    {
      "deviceId": "test-001",
      "level": "warning",
      "message": "Infusion bag is almost empty",
      "isResolved": false,
      "timestamp": "..."
    }
  ]
}
```

This happens before any `subscribe` message. Resolved notifications are excluded. Documents created before `isResolved` existed are treated as unresolved because the query uses `isResolved != true`.

### 6.7 REST history endpoint

`GET /history` reads older documents directly from MongoDB. Unlike the WebSocket snapshot, it is not limited to 30 documents and supports pagination.

| Query parameter | Required | Description |
|---|---|---|
| `label` | yes | Concrete label only, e.g. `data/test-001`. Wildcards are rejected. |
| `limit` | no | Documents per page, default `30`, maximum `200`. |
| `before` | no | 24-character hex `_id` cursor; returns documents older than the cursor. |
| `after` | no | 24-character hex `_id` cursor; returns documents newer than the cursor. |

Request:

```
GET /history?label=data/test-001&limit=50
```

Response:

```json
{
  "label": "data/test-001",
  "category": "data",
  "data": [ /* documents from MongoDB */ ],
  "limit": 50,
  "nextCursor": "6b0325dc4c54dd8e54043d2f",
  "hasMore": true
}
```

To read the next page, pass the returned cursor as `before`:

```
GET /history?label=data/test-001&limit=50&before=6b0325dc4c54dd8e54043d2f
```

Stop when `hasMore` is `false`.

Notes:

- Results are sorted by `_id` descending, which approximates insertion order.
- The label category selects the collection; a concrete `deviceId` segment adds a `deviceId` filter.
- Error responses use `{"error": "..."}` with HTTP status `400` (bad request) or `500` (server error).
- Only `GET` is allowed; other methods receive `405`.
- The endpoint sends `Access-Control-Allow-Origin: *` so browser dashboards on another origin can call it.

## 7. MQTT topic reference

Prefix: `medical/infusion/`

| Topic | Direction | Payload |
|---|---|---|
| `medical/infusion/data/<deviceId>` | device → server | `InfusPayload` |
| `medical/infusion/ack/<deviceId>` | device → server | `Acknowlegdement` |
| `medical/infusion/command/<deviceId>` | server → device | `Command` |
| `medical/infusion/error/<deviceId>` | both directions | `ErrorMessage` |
| `medical/infusion/notify/<deviceId>` | both directions | `Notification` |

Server subscription: `medical/infusion/#`.

Example `InfusPayload`:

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

Example `Acknowlegdement`:

```json
{
  "deviceId": "test-001",
  "commandId": "6b0325dc4c54dd8e54043d2f"
}
```

Example `Notification`:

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

Known levels are `low`, `mid`, `warning`, and `critical`; other values are accepted. `isResolved` defaults to `false` when a device omits it.

## 8. Data storage

Database: `infus`

| Collection | Contents | Written by |
|---|---|---|
| `data` | Infusion reading history | `data` path (MQTT or WS) |
| `command` | Control commands and their status | `command` path (insert), `ack` path (`$set` update) |
| `error` | Device error history | `error` path |
| `notify` | Warning notification history | `notify` path |

`timestamp` is added by the server when processing a payload. A command `_id` is an `ObjectID`; the `commandId` in an acknowledgement must be its 24-character hex representation.

## 9. Data models

| Model | File | Used for |
|---|---|---|
| `InfusData`, `InfusPayload` | `src/models/mqtt_model.go` | Infusion sensor data. |
| `Acknowlegdement`, `ErrorMessage`, `Notification` | `src/models/mqtt_model.go` | Device acknowledgement, errors, and warning notifications. |
| `Command[T]` | `src/models/websocket_model.go` | Control commands. |
| `WSRequest`, `WSAck`, `WSSnapshot` | `src/models/websocket_model.go` | WebSocket protocol. |
| `WebsocketPayload[T]` | `src/models/websocket_model.go` | Event envelope sent to clients. |

## 10. Security and limitations

- `CheckOrigin` currently allows every origin; there is **no authentication**. Do not expose the server publicly before adding a token or API key.
- Any client may publish to every known category. Consider per-device restrictions if needed.
- MQTT and MongoDB connections do not have dedicated retry/health-check logic; the paho client and Mongo driver handle most cases internally.
- Snapshots are limited to 30 documents per label to keep messages small. For older data, use `GET /history`.
- REST history uses `_id` cursors. Timestamp range filters are not supported yet because `timestamp` is stored as a display string rather than a BSON date.
- The connect-time notification snapshot includes every unresolved document. Add a limit if the backlog can grow large.
- `GET /history` currently allows all origins; add authentication/authorization before exposing it publicly.
- A full writer buffer drops messages; the server log records the event.

## 11. Troubleshooting

| Symptom | Likely cause | Action |
|---|---|---|
| A client receives no data | Label does not match because of wildcard semantics | Use `data/#` for all devices. |
| Ack does not update the command | `commandId` is not a 24-character hex `ObjectID` | Ensure it comes from the command `_id`. |
| No messages at all | Broker or MongoDB is unavailable | Check `.env` and startup logs. |
| `send buffer full` in logs | Client is too slow | Increase the writer buffer or reduce publish frequency. |
| Duplicate messages | The `__origin` marker was lost because the payload was not an object | Ensure `data` is a JSON object. |
| `/history` returns 400 | The label contains a wildcard, or the cursor is not a 24-character hex ObjectID | Use a concrete label and the `nextCursor` from the previous response. |

## 12. Related documentation

- `docs/Implementation.md` — design and implementation decisions.
- `docs/Docs.md` — feature and technical documentation (this file).
- `docs/Request.md` — WebSocket request body reference.
- `dokumentasi.txt` — change log (ignored by git).
- `docs/ws-example.json`, `docs/mqtt-example.json`, `docs/ack-example.json` — legacy payload examples; new protocol examples are in this document.
