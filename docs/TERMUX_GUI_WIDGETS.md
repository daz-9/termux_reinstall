# Termux:GUI Home-Screen Widgets (`RemoteViews`) Reference

Quick reference for building Android home-screen widgets with **Termux:GUI `0.1.6` (v7)** from C or Python without hitting upstream traps.

---

## Critical Gotchas (Read First)

1. **Do NOT use `libtermuxgui.so` (`termux-gui-c 0.1.3-9`) for remote layouts / widgets:**
   - Upstream `tareksander/termux-gui-c-bindings` `src/remote.cpp` creates `proto0::Method m` and `proto0::<Req> r` but **never attaches `r` to `m`** (`*m.mutable_<method>() = r;` is missing in every `tgui_remote_*` function, and `*v = res.id()` is missing in `REMOTE_CREATE_POST`).
   - Every `tgui_remote_*` call fails with `TGUI_ERR_MESSAGE (4)`.
   - **Solution:** Speak Termux:GUI's official **JSON protocol (`0x01`)** directly in C over abstract `AF_UNIX` sockets (zero external dependencies), or use Python's `termuxgui.RemoteViews`.

2. **Do NOT call `addRemoteLinearLayout` on `Termux:GUI 0.1.6`:**
   - In `Termux:GUI 0.1.6` (`protocol/json/v0/HandleRemote.kt`), `addRemoteLinearLayout` is commented out (`// Doesn't work currently`). Sending it produces **no response**, causing `recv()` to block indefinitely.
   - **Solution:** `remote_view_root` is already a vertical `LinearLayout`. Omit `"parent"` when adding views (`addRemoteTextView`, `addRemoteProgressBar`, `addRemoteButton`, `addRemoteImageView`, `addRemoteFrameLayout`) to stack them vertically.

3. **Always set `SO_RCVTIMEO` on the accepted `main_fd`:**
   - Setting `SO_RCVTIMEO` only on the listening socket does not protect `recv()` on the accepted connection if an unsupported method is sent.
   - Use `sigaction()` without `SA_RESTART` so `SIGINT`/`SIGTERM` interrupt blocking I/O cleanly.

4. **Color format difference:**
   - **JSON protocol (`0x01`):** signed 32-bit `0xAARRGGBB` (`(int32_t)0xEB1E1E2E` → negative JSON int).
   - **C Protobuf (`libtermuxgui.so`):** `0xAABBGGRR` (`R` in LSB).

---

## Protocol Handshake (Pure C, JSON `0x01`)

1. Generate two random alphanumeric socket names (`main_name`, `event_name`, ~36 chars).
2. Bind & `listen(fd, 1)` on two **abstract** `AF_UNIX` `SOCK_STREAM` sockets:
   - `addr.sun_path[0] = '\0'; memcpy(addr.sun_path + 1, name, nlen);`
   - `socklen_t slen = offsetof(struct sockaddr_un, sun_path) + 1 + nlen;`
3. Broadcast intent to Termux:GUI (redirect stdout/stderr to `/dev/null`):
   ```sh
   am broadcast -n com.termux.gui/.GUIReceiver \
     --es mainSocket <main_name> --es eventSocket <event_name>
   ```
4. `accept()` on `main` then `event` listeners.
5. Verify both peers via `getsockopt(fd, SOL_SOCKET, SO_PEERCRED, &cred, &len)` → require `cred.uid == getuid()`.
6. Set `SO_RCVTIMEO` (e.g. 5s) on `main_fd`.
7. Send 1 byte `0x01` (JSON protocol v0) on `main_fd`; read 1 byte ack (must be `0x00`).

---

## Message Framing

Every request and response is:
- **4-byte big-endian `uint32_t` length** (`htonl(len)` / `ntohl(len)`)
- **UTF-8 JSON payload** of `len` bytes (no trailing newline needed)

---

## Supported RemoteViews Methods (`Termux:GUI 0.1.6`)

### Request / Response (read integer ID reply)
| Method | Params | Returns |
|---|---|---|
| `createRemoteLayout` | *(none)* | `rid` (int) |
| `addRemoteFrameLayout` | `{"rid": R}` *(optional `"parent": P`)* | `id` (int, `-1` on error) |
| `addRemoteTextView` | `{"rid": R}` *(optional `"parent": P`)* | `id` (int) |
| `addRemoteButton` | `{"rid": R}` *(optional `"parent": P`)* | `id` (int) |
| `addRemoteImageView` | `{"rid": R}` *(optional `"parent": P`)* | `id` (int) |
| `addRemoteProgressBar` | `{"rid": R}` *(optional `"parent": P`)* | `id` (int) |

### Fire-and-Forget (no reply)
| Method | Params |
|---|---|
| `setRemoteBackgroundColor` | `{"rid": R, "id": ID, "color": INT32_ARGB}` |
| `setRemotePadding` | `{"rid": R, "id": ID, "left": L, "top": T, "right": R, "bottom": B}` |
| `setRemoteText` | `{"rid": R, "id": ID, "text": "..."}` |
| `setRemoteTextSize` | `{"rid": R, "id": ID, "size": N, "px": false}` *(dp/sp when `px: false`)* |
| `setRemoteTextColor` | `{"rid": R, "id": ID, "color": INT32_ARGB}` |
| `setRemoteProgressBar` | `{"rid": R, "id": ID, "max": 100, "progress": P}` |
| `setRemoteVisibility` | `{"rid": R, "id": ID, "vis": 0\|1\|2}` *(0=gone, 1=invisible, 2=visible)* |
| `setRemoteImage` | `{"rid": R, "id": ID, "img": "<base64 png/jpg>"}` |
| `setWidgetLayout` | `{"rid": R, "wid": "<widget-uuid>"}` |
| `deleteRemoteLayout` | `{"rid": R}` |

---

## Reusing Existing Telemetry

Spawn `~/.local/bin/qs-native-go sys-diag` (or legacy `~/.local/bin/qs-native sys-diag`) over a `pipe2(..., O_CLOEXEC)` and read newline-delimited JSON samples every ~2s (`cpu`, `gpu`, `mem_used`, `mem_total`, `mem_pct`, `bat_pct`, `bat_status`, `temp_c`, `watts`, `wifi_ok`, `wifi_rate`, `wifi_rssi`, `ip`). On exit, `kill(child, SIGKILL)` + `waitpid()` so the child doesn't stall shutdown.
