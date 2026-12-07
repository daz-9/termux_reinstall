#!/data/data/com.termux/files/usr/bin/bash
trap '' HUP TERM INT

PREFIX="${PREFIX:-/data/data/com.termux/files/usr}"
export PATH="$HOME/.local/bin:$PATH"
XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-$PREFIX/tmp}"
DISPLAY="${DISPLAY:-:0}"
DISP_NUM="${DISPLAY#:}"

MALI_STATE="$XDG_RUNTIME_DIR/.mali_dvfs_orig"
if [ -r "$MALI_STATE" ]; then
  if command -v su >/dev/null 2>&1; then
    orig_hl=""
    orig_ps=""
    # shellcheck disable=SC1090
    . "$MALI_STATE" 2>/dev/null || true
    rm -f "$MALI_STATE"
    case "$orig_hl" in
      ''|*[!0-9]*) orig_hl="" ;;
    esac
    case "$orig_ps" in
      ''|*[!0-9]*) orig_ps="" ;;
    esac
    if [ -n "$orig_hl" ] || [ -n "$orig_ps" ]; then
      su -c "
        [ -n '$orig_hl' ] && [ -w /sys/class/misc/mali0/device/highspeed_load ] && echo '$orig_hl' > /sys/class/misc/mali0/device/highspeed_load 2>/dev/null || true
        [ -n '$orig_ps' ] && [ -w /sys/class/misc/mali0/device/polling_speed ] && echo '$orig_ps' > /sys/class/misc/mali0/device/polling_speed 2>/dev/null || true
      " >/dev/null 2>&1 || true
    fi
  else
    rm -f "$MALI_STATE"
  fi
fi

# Graceful compositor exit first
if [ -n "${SWAYSOCK:-}" ] && command -v swaymsg >/dev/null 2>&1; then
  swaymsg exit >/dev/null 2>&1 || true
fi

# Graceful SIGTERM to session daemons and clients (allows qs-native-go to close rish/D-Bus cleanly)
pkill -f "qs-native-go" 2>/dev/null || true
for proc in quickshell qs-native shoji-bar-4 swaybg rofi foot Xwayland wl-paste cliphist termux-x11 pactl; do
  pkill -x "$proc" 2>/dev/null || true
done

sleep 0.4

# Force-kill any remaining Wayland session processes
pkill -9 -f "qs-native-go" 2>/dev/null || true
for proc in quickshell qs-native shoji-bar-4 swaybg swayfx sway Xwayland rofi foot wl-paste cliphist termux-x11 pactl; do
  pkill -9 -x "$proc" 2>/dev/null || true
done
pkill -9 -f "com.termux.x11" 2>/dev/null || true

# Kill root-owned evdev keyboard bridge if running
if command -v su >/dev/null 2>&1; then
  su -c 'pkill -x tgui-evdev-kbd 2>/dev/null; sleep 0.1; pkill -9 -x tgui-evdev-kbd 2>/dev/null' >/dev/null 2>&1 || true
fi

# Stop audio and D-Bus session bus
if command -v pulseaudio >/dev/null 2>&1; then
  pulseaudio --kill >/dev/null 2>&1 || true
fi
if [ -n "${DBUS_SESSION_BUS_PID:-}" ]; then
  kill "$DBUS_SESSION_BUS_PID" 2>/dev/null || true
fi

# Clean up runtime sockets and lockfiles
rm -f \
  "$XDG_RUNTIME_DIR/.X11-unix/X${DISP_NUM}" \
  "$XDG_RUNTIME_DIR/.X${DISP_NUM}-lock" \
  "$XDG_RUNTIME_DIR"/wayland-* \
  "$XDG_RUNTIME_DIR"/sway-ipc.* \
  "$XDG_RUNTIME_DIR"/swayfx-evdev-kbd.sock \
  "$XDG_RUNTIME_DIR"/shoji-bar-4.*.sock \
  "$XDG_RUNTIME_DIR"/qs-native.dbus
