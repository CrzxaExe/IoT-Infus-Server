# Implementation Design — Label-Based Pub/Sub for WebSocket

> Status: approved for implementation. This document records the design decisions that the implementation follows.

## 1. Initial state

| Component | Current behavior | Problem for the new requirement |
|---|---|---|
| `src/config/websocket.go` | `Hub` stores `map[*websocket.Conn]bool` and a single `Broadcast` channel. | Every MQTT message is sent to every WebSocket client; there is no filtering. |
| `src/config/mqtt.go` | Subscribes to `medical/infusion/data/#` and `medical/infusion/ack/#`, writes to MongoDB, then calls `hub.Broadcast`. | No mapping from topic to a specific client. |
| `src/handler/websocket_handler.go` | Sends a snapshot of 30 `data` + 30 `command` documents on connect, then only accepts `type: "set"`. | The snapshot is broadcast to all clients; there is no general subscribe/publish. |
| `main.go` | Subscribes to each entry of `TOPIC_SUBSCRIBE`. | Needs a single wildcard subscription instead. |
| Tests | No `_test.go` files. | Wildcard matching and hub routing need coverage. |

## 2. Goals

1. Let WebSocket clients **subscribe** to one or more labels and receive only messages for those labels.
2. Let clients **unsubscribe** and **publish** to a specific label.
3. Forward every WebSocket publish to **MongoDB** and the **MQTT broker**.
4. Support MQTT wildcards `+` and `#` in labels.
5. Reply to every control command with an ACK carrying the original `requestId`.
6. Deliver the initial snapshot according to subscribed labels instead of broadcasting it.
7. Deliver a published message back to the publisher if that client is subscribed to the label.
8. Expose a REST endpoint for reading older data with pagination.
9. Treat `error` and `notify` as critical: persist both and broadcast them to every WebSocket client without requiring a subscription.
10. Support multiple notification levels and an `isResolved` flag, and send only unresolved notifications to a client when it connects.

## 3. Terminology: label versus topic

Two distinct names are used intentionally to avoid confusion:

| Side | Name | Example |
|---|---|---|
| MQTT / broker | **topic** | `medical/infusion/data/test-001` |
| WebSocket / client | **label** | `data/test-001` |

Mapping rules:

```
MQTT topic = "medical/infusion/" + label
WS label   = MQTT topic without the "medical/infusion/" prefix
```

Allowed label schema:

```
<category>[/<deviceId>]
```

- Categories: `data`, `ack`, `command`, `error`.
- `deviceId` is optional and must be a single segment without `/`.
- Wildcards are subscribe-only: `+` matches exactly one segment, `#` matches the remaining segments and must be last.
- Examples of valid labels: `data`, `data/test-001`, `data/+`, `ack/#`, `command`, `#`.
- Publish labels must be concrete; `+` and `#` are rejected.

Wildcard semantics follow MQTT exactly: subscribing to `data` does **not** receive `data/test-001`; use `data/#` or `data/+`.

## 4. Target architecture

```
 IoT device ──publish──▶ MQTT broker
                              │ subscribe medical/infusion/#
                              ▼
                     MQTT handler (config/mqtt.go)
                              │ label = TopicToLabel(topic)
                              ▼
                     Dispatcher (service/dispatcher.go)
                     ├─ parse payload by category
                     ├─ write / update MongoDB
                     └─ hub.Publish(label, event)
                              │ MatchLabel(pattern, label)
                              ▼
                 WS clients subscribed to the matching label

 Error / notify payloads ──▶ Dispatcher ──▶ hub.BroadcastAll(event)
                                              │ no subscription filter
                                              ▼
                                      every connected WS client

 WS client ──{action:"publish"}──▶ WS handler
                                   │ validate label
                                   ▼
                              Dispatcher(fromWS=true)
                              ├─ write / update MongoDB
                              ├─ publish to MQTT (with origin marker)
                              ├─ hub.Publish(label, event) → includes publisher
                              └─ send {type:"published"} ack to publisher
```

### WebSocket publish flow

All known labels may be published by a WebSocket client. Because the server also subscribes to `medical/infusion/#`, messages published by the server itself are echoed back. To prevent duplicate database writes and duplicate deliveries:

- Before publishing to the broker, the dispatcher injects `"__origin": "websocket"` into the JSON payload.
- When the MQTT handler receives a payload with that marker, it ignores the message; the WebSocket path already handled the database write and fan-out.
- Model structs ignore unknown JSON fields, so the extra marker is harmless on the device side.

The publish payload must be a JSON object so the marker can be injected. Non-object payloads are rejected with an `error` ACK.

## 5. WebSocket protocol

All messages are JSON text frames.

### 5.1 Client → server commands

```json
{ "action": "subscribe", "requestId": "r1", "labels": ["data/+", "ack/#"], "replay": true }
{ "action": "unsubscribe", "requestId": "r2", "labels": ["data/+"] }
{ "action": "publish", "requestId": "r3", "label": "command/test-001", "data": { "...": "..." } }
```

| Field | Type | Description |
|---|---|---|
| `action` | string | `subscribe`, `unsubscribe`, `publish` (required). |
| `requestId` | string | Client-chosen id, echoed back in the ACK. |
| `labels` | string[] | Labels for subscribe/unsubscribe. |
| `label` | string | Concrete label for publish. |
| `data` | any | Publish payload; must be a JSON object. |
| `replay` | bool | Defaults to `true`. `false` skips the snapshot. |

The legacy format `{ "type": "set", "deviceId": "...", ... }` is still accepted as a deprecated alias for publishing to `command` (or `command/<deviceId>` when `deviceId` is present).

### 5.2 Server → client control replies

```json
{ "type": "subscribed", "requestId": "r1", "labels": ["data/+", "ack/#"], "data": { "data/+": [ ... ] } }
{ "type": "unsubscribed", "requestId": "r2", "labels": ["data/+"] }
{ "type": "published", "requestId": "r3", "label": "command/test-001" }
{ "type": "error", "requestId": "r3", "message": "invalid label" }
```

### 5.3 Server → client data events

```json
{ "type": "data", "data": { "deviceId": "test-001", "...": "..." } }
{ "type": "acknowledgement", "data": { "_id": "...", "isSuccess": true, "...": "..." } }
{ "type": "command", "data": { "_id": "...", "deviceId": "...", "...": "..." } }
{ "type": "deviceError", "data": { "deviceId": "...", "error": "...", "isFixed": false } }
```

`type: "error"` is reserved for control errors (validation, database, publish). Errors reported by a device use `type: "deviceError"`.

## 6. File-by-file changes

| File | Action | Details |
|---|---|---|
| `src/constants/label.go` | added | Known label categories (`data`, `ack`, `command`, `error`, `notify`) and the `__origin` marker constants. |
| `src/constants/notification.go` | added | Known notification levels: `low`, `mid`, `warning`, `critical`. |
| `src/constants/mqtt_const.go` | changed | `TOPIC_SUBSCRIBE` removed; wildcard subscription is used in `main.go`. |
| `src/utils/label.go` | added | `ValidateLabel`, `MatchLabel`, `LabelToTopic`, `TopicToLabel`, `LabelCategory`, `LabelDevice`, `MarkOrigin`, `IsOrigin`. |
| `src/models/websocket_model.go` | changed | Added `WSRequest`, `WSAck`, `WSSnapshot`, `EventNotification`, `EventNotificationSnapshot`; `WebsocketJoinData` removed. |
| `src/models/mqtt_model.go` | changed | Added `timestamp` to `ErrorMessage` and a `Notification` model with `level`, `isRead`, and `isResolved`. |
| `src/config/websocket.go` | rewritten | Label-based hub with `Subscribe`, `Unsubscribe`, `Deliver`, `Publish`, and `BroadcastAll` for critical categories; per-client writer. `Run()` and the old global `Broadcast` channel were removed. |
| `src/service/dispatcher.go` | added | Shared pipeline for MQTT and WS publish, `notify` handling, critical broadcast flag, and database snapshots. |
| `src/service/history.go` | added | Paginated history query with `_id` cursors, sentinel validation errors, and `notify` collection mapping. |
| `src/service/notification.go` | added | `UnresolvedNotifications` query filtered on `isResolved != true`. |
| `src/models/history_model.go` | added | `HistoryResponse` and `APIError` for the REST endpoint. |
| `src/handler/history_handler.go` | added | `GET /history` request parsing, validation, and JSON responses. |
| `src/handler/history_handler_test.go` | added | Unit tests for method, label, and limit validation. |
| `src/service/history_test.go` | added | Unit tests for `_id` extraction and collection mapping, including `notify`. |
| `src/models/notification_test.go` | added | Unit tests for the `isResolved` JSON field and known notification levels. |
| `src/config/mqtt.go` | changed | Thin handler: map topic → label, skip echoes, call dispatcher. |
| `src/handler/websocket_handler.go` | rewritten | `action` parsing, validation, ACKs, snapshots, unresolved-notification snapshot on connect, legacy `set` alias. |
| `main.go` | changed | Initialize dispatcher, attach MQTT client, subscribe to `medical/infusion/#`, register `/ws` and `/history`. |
| `src/config/database.go` | changed | Fixed cursor close order, `ObjectID` filter, and `$set` update. |
| `src/utils/label_test.go` | added | Unit tests for wildcards, validation, mapping, origin marker, and the `notify` category. |
| `src/config/websocket_test.go` | added | Unit tests for label routing and `BroadcastAll` in the hub. |
| `dokumentasi.txt` | added | Record of every change, addition, and deletion. |
| `.gitIgnore` | changed | `dokumentasi.txt` added to the ignore list. |
| `docs/Implementation.md` | added | This design document. |
| `docs/Docs.md` | added | Feature and technical documentation. |
| `docs/Request.md` | added | WebSocket request body reference for all client messages. |

## 7. Existing bugs fixed as part of this work

1. **Acknowledgements never matched a command** — `commandId` is a hex string while `_id` is an `ObjectID`. Fixed with `bson.ObjectIDFromHex`.
2. **Command update had no operator** — `UpdateOne` received a full document; MongoDB requires `$set`. Fixed by setting `isSuccess` and `successTimestamp` explicitly.
3. **Possible panic in `FetchData`** — `defer cursor.Close(ctx)` ran before the error check; it now runs after a successful `Find`.
4. **`log.Fatal` in the WebSocket handler** — a single database failure killed the server. Replaced with `log.Println` plus an error ACK.

These bugs sit directly on the touched data path, so they were included in this implementation and recorded in `dokumentasi.txt`.

## 8. Decisions and risks

| Decision | Reason |
|---|---|
| Label = topic suffix | Clients do not need to know the broker prefix; the two terms stay distinct. |
| All categories are publishable | Matches the requirement, still validated against an allowlist. |
| ACK for every control command | Clients can correlate replies via `requestId`. |
| Publisher receives its own message | Default MQTT behavior. |
| Snapshot inside the subscribe ACK | Avoids an extra round trip and prevents data being sent to non-subscribers. |
| `__origin` marker | Prevents echoed publishes from becoming duplicate writes and events. |
| Per-client writer with buffered channel | A slow client cannot block the MQTT ingestion goroutine. |
| Cursor pagination with `_id` for history | Stable ordering without adding a new index; works with existing ObjectIDs. |
| `error` and `notify` bypass subscriptions | They are safety-critical, so every connected client must see them immediately. |
| Only unresolved notifications are replayed on connect | Resolved items are noise; `isResolved != true` also matches legacy documents without the field. |
| Notification levels are open-ended | `low`/`mid`/`warning`/`critical` are provided as constants, but custom values are not rejected. |

Known risks:

- There is no authentication or authorization yet; `CheckOrigin` still allows every origin. This must be added before production use.
- When a writer buffer is full, messages are dropped and logged (preferred over unbounded memory growth).
- A `+` wildcard snapshot currently returns the latest 30 documents of the category without a device filter; this is intentionally simple.

## 9. Implementation order and verification

1. Constants and label utilities with unit tests.
2. WebSocket protocol models.
3. Label-based hub with per-client writers.
4. Dispatcher, then refactor the MQTT handler to use it.
5. WebSocket handler and snapshots.
6. `main.go`, database fixes, documentation, change log.
7. Verify with `go build ./...`, `go test ./...`, and `go vet ./...`.

## 10. End-to-end example

1. A device publishes sensor data to `medical/infusion/data/test-001` with an `InfusPayload`.
2. The server maps it to label `data/test-001`, stores it in the `data` collection, and emits a `type: "data"` event only to clients subscribed to `data/test-001`, `data/+`, `data/#`, or `#`.
3. Client A subscribes to `data/+` and `command`; it receives the event above. Client B, subscribed only to `ack/#`, receives nothing.
4. Client A publishes to `command/test-001`. The server stores the command, publishes it to `medical/infusion/command/test-001`, emits a `type: "command"` event to subscribers of that label (including client A), and replies with `published`.
5. The device sends an acknowledgement. The server finds the command by `commandId`, marks `isSuccess`, and emits `type: "acknowledgement"` to subscribers of `ack/#`.

## 11. REST history endpoint

The WebSocket snapshot answers "give me the latest data for this label", but it is capped at 30 documents and only runs on subscribe. A REST endpoint was added for arbitrary older data.

### 11.1 Contract

```
GET /history?label=<concrete-label>&limit=<1-200>&before=<object-id>&after=<object-id>
```

- `label` is required and must be concrete; wildcards are rejected.
- `limit` defaults to 30 and is capped at 200.
- `before` / `after` are 24-character hex `ObjectID` cursors.
- Results are sorted by `_id` descending. The service fetches `limit + 1` documents; the extra row only determines `hasMore` and is not returned.
- `nextCursor` is the `_id` of the last returned document and is passed back as `before` for the next page.
- The label category selects the collection; a device segment adds a `deviceId` filter.

Errors use sentinel errors (`ErrInvalidLabel`, `ErrInvalidCursor`, `ErrUnknownCategory`) so the handler can distinguish bad input (`400`) from database failures (`500`).

### 11.2 Why `_id` cursors instead of timestamps

Existing `timestamp` fields are strings produced by `time.Now().String()`, so lexicographic range queries are unreliable. `_id` is already an indexed `ObjectID` on every document, which gives stable pagination without a migration or new index. Timestamp range filtering can be added later if timestamps are stored as BSON dates.

### 11.3 Known limitations

- No wildcard labels, no timestamp filters, and no aggregation.
- The endpoint has no authentication and sends `Access-Control-Allow-Origin: *`.
- `after` uses the same descending order; it returns documents newer than the cursor, closest first.

## 12. Critical categories: error and notify

### 12.1 Requirement

Errors and warning notifications from devices are safety-critical. Clients must receive them even when they have not subscribed to any label, and both must be persisted.

### 12.2 Implementation

- `LABEL_NOTIFY` was added to the known categories, so `medical/infusion/notify/<deviceId>` is received by the existing wildcard subscription.
- The `Notification` model captures `deviceId`, optional `patientId`/`roomId`, `level`, `message`, `isRead`, `isResolved`, and a server-generated `timestamp`. Known levels are `low`, `mid`, `warning`, and `critical`; an omitted level defaults to `low`, and custom values are preserved.
- The dispatcher stores notifications in the `notify` collection and errors in the `error` collection.
- Both categories set a `broadcastAll` flag. After persistence, the dispatcher calls `Hub.BroadcastAll` instead of `Hub.Publish(label, ...)`.
- `BroadcastAll` iterates `h.clients` under a read lock and enqueues the event to every connection; it never consults `byLabel`.
- Events use `type: "deviceError"` and `type: "notification"`.

Because the critical message is emitted only through `BroadcastAll`, there is no duplicate delivery to clients subscribed to `error/#` or `notify/#`.

### 12.3 Effects on other features

- `GET /history?label=notify/<deviceId>` reads the notification history; `GET /history?label=error/<deviceId>` reads the error history.
- A `#` subscribe snapshot now includes a `notify` group in addition to `data`, `command`, and `error`.
- WebSocket clients can also publish to `error` and `notify`; those publishes take the same broadcast path.

### 12.4 Connect-time unresolved notification snapshot

Every new WebSocket connection immediately receives an `EventNotificationSnapshot` event:

```json
{ "type": "notificationSnapshot", "data": [ /* unresolved Notification documents */ ] }
```

`Dispatcher.UnresolvedNotifications` queries `notify` with `isResolved != true`, sorted by `_id` descending. The filter uses `$ne: true` rather than `false` so documents created before `isResolved` existed are still returned. The handler delivers the snapshot directly to the new client via `Hub.Deliver`, before the read loop starts, so no `subscribe` message is required.

A race is possible if a notification is broadcast in the moment between connection registration and the query: the client may see the same notification twice (once from the broadcast, once from the snapshot). This is acceptable for a safety-oriented stream.

### 12.5 Known limitation

Broadcast cannot guarantee that a client actually processed the message: a full per-client send buffer still drops messages and logs a warning. The broadcast bypasses subscription filtering, not backpressure handling. The connect-time snapshot currently has no limit, so a large unresolved backlog produces a large message.

