# cmuxd-headless (Go)

Minimal Linux-friendly headless runtime for compatibility-oriented command/RPC development.

## Commands

1. `cmuxd-headless version`
2. `cmuxd-headless serve --stdio`

## Transport

Requests and responses are newline-delimited JSON frames over stdio.

Request shape:

```json
{"id":"1","method":"system.ping","params":{}}
```

Response shape:

```json
{"id":"1","ok":true,"result":{"pong":true}}
```

Error shape:

```json
{"id":"1","ok":false,"error":{"code":"invalid_params","message":"..."}}
```

## Supported methods (skeleton)

1. `system.ping`
2. `system.capabilities`
3. `system.identify`
4. `workspace.list|create|select|current|close`
5. `pane.list|focus|surfaces|create`
6. `surface.list|focus|split|create|close|send_text|send_key|refresh|health`

Notes:

1. This is an in-memory skeleton implementation intended for compatibility bring-up.
2. IDs are UUID strings.
3. Object references accept IDs; workspace/pane/surface index aliases are also supported for convenience.
