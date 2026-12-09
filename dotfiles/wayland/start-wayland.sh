#!/data/data/com.termux/files/usr/bin/bash
set -u

PREFIX="${PREFIX:-/data/data/com.termux/files/usr}"
export PATH="$HOME/.local/bin:$PATH"
export DISPLAY="${DISPLAY:-:0}"
DISP_NUM="${DISPLAY#:}"
export TERMUX_X11_DISPLAY="$DISPLAY"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-$PREFIX/tmp}"
export TMPDIR="${TMPDIR:-$XDG_RUNTIME_DIR}"
export XDG_CONFIG_HOME="${XDG_CONFIG_HOME:-$HOME/.config}"
export XDG_SESSION_TYPE="wayland"
export XCURSOR_THEME="TouchDot-Mocha"
export XCURSOR_SIZE="32"
export WLR_NO_HARDWARE_CURSORS="1"

BACKEND="tgui"
WM="swayfx"
USER_RENDERER="${WLR_RENDERER:-}"
NATIVE_EGL="${SWAYFX_NATIVE_EGL:-}"
TOUCH_MODE="${SWAYFX_TGUI_TOUCH_MODE:-}"
SHELL_UI="${SWAYFX_SHELL:-quickshell}"
for arg in "$@"; do
  case "$arg" in
    --tgui)       BACKEND="tgui"; NATIVE_EGL="0" ;;
    --native-egl|--tgui-egl) BACKEND="tgui"; NATIVE_EGL="1" ;;
    --x11)        BACKEND="x11"; NATIVE_EGL="0" ;;
    --touch)      TOUCH_MODE="touch" ;;
    --mouse)      TOUCH_MODE="mouse" ;;
    --touch-mode=*) TOUCH_MODE="${arg#--touch-mode=}" ;;
    --shoji)      SHELL_UI="shoji" ;;
    --quickshell) SHELL_UI="quickshell" ;;
    --m3e-qs)     SHELL_UI="m3e-qs" ;;
    --shell=*)    SHELL_UI="${arg#--shell=}" ;;
    --renderer=*) USER_RENDERER="${arg#--renderer=}" ;;
    swayfx|sway) WM="$arg" ;;
    labwc)
      echo "[-] labwc is deprecated; use swayfx or sway instead" >&2
      exit 1
      ;;
    -h|--help)
      echo "Usage: $(basename "$0") [swayfx|sway] [--native-egl|--tgui|--x11] [--touch|--mouse] [--shoji|--quickshell|--m3e-qs] [--renderer=pixman|gles2|vulkan]"
      exit 0
      ;;
  esac
done
export SWAYFX_SHELL="$SHELL_UI"

if [ -z "$NATIVE_EGL" ]; then
  if [ "$BACKEND" = "tgui" ] && [ "$WM" = "swayfx" ] && [ "$USER_RENDERER" != "pixman" ]; then
    NATIVE_EGL="1"
  else
    NATIVE_EGL="0"
  fi
fi

choose_touch_mode() {
  local -a labels=("Direct Touchscreen (default)" "Mouse / Touchpad")
  local -a values=("touch" "mouse")
  local idx=0 key="" seq="" i=0

  tput civis >&2 2>/dev/null || true
  trap 'tput cnorm >&2 2>/dev/null || true' RETURN

  while true; do
    printf '\r\033[JTermux:GUI input mode (↑/↓ or j/k, Enter to confirm):\n' >&2
    for i in "${!labels[@]}"; do
      if [ "$i" -eq "$idx" ]; then
        printf '  \033[1;34m> %s\033[0m\n' "${labels[$i]}" >&2
      else
        printf '    %s\n' "${labels[$i]}" >&2
      fi
    done

    IFS= read -rsn1 key || { printf '%s\n' "${values[0]}"; return 0; }
    if [ "$key" = $'\x1b' ]; then
      IFS= read -rsn2 -t 0.05 seq || seq=""
      case "$seq" in
        "[A") idx=$(( (idx - 1 + ${#labels[@]}) % ${#labels[@]} )) ;;
        "[B") idx=$(( (idx + 1) % ${#labels[@]} )) ;;
      esac
    elif [ "$key" = "k" ] || [ "$key" = "K" ]; then
      idx=$(( (idx - 1 + ${#labels[@]}) % ${#labels[@]} ))
    elif [ "$key" = "j" ] || [ "$key" = "J" ]; then
      idx=$(( (idx + 1) % ${#labels[@]} ))
    elif [ -z "$key" ]; then
      printf '\r\033[J' >&2
      printf '%s\n' "${values[$idx]}"
      return 0
    fi
    printf '\033[%dA' $(( ${#labels[@]} + 1 )) >&2
  done
}

if [ "$BACKEND" = "tgui" ]; then
  if [ -z "$TOUCH_MODE" ]; then
    if [ -t 0 ] && [ -t 2 ]; then
      TOUCH_MODE="$(choose_touch_mode)"
    else
      TOUCH_MODE="touch"
    fi
  fi
  export SWAYFX_TGUI_TOUCH_MODE="$TOUCH_MODE"
fi

export WLR_BACKENDS="$BACKEND"

kill_procs() {
  for proc in "$@"; do
    pkill -x "$proc" 2>/dev/null || true
  done
}

MALI_STATE="$XDG_RUNTIME_DIR/.mali_dvfs_orig"

restore_root_boost() {
  [ -r "$MALI_STATE" ] || return 0
  command -v su >/dev/null 2>&1 || { rm -f "$MALI_STATE"; return 0; }
  local orig_hl="" orig_ps=""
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
}

cleanup() {
  restore_root_boost
  kill_procs quickshell qs-native shoji-bar-4 swaybg swayfx sway Xwayland polybar sxhkd bspwm termux-x11
  pkill -f "qs-native-go" 2>/dev/null || true
  if command -v su >/dev/null 2>&1; then
    su -c 'pkill -x tgui-evdev-kbd 2>/dev/null || true' >/dev/null 2>&1 || true
  fi
  rm -f "$XDG_RUNTIME_DIR/.X11-unix/X${DISP_NUM}" "$XDG_RUNTIME_DIR/.X${DISP_NUM}-lock" "$XDG_RUNTIME_DIR"/wayland-* "$XDG_RUNTIME_DIR"/sway-ipc.* "$XDG_RUNTIME_DIR"/swayfx-evdev-kbd.sock "$XDG_RUNTIME_DIR"/shoji-bar-4.*.sock "$XDG_RUNTIME_DIR"/qs-native.dbus
}
trap cleanup EXIT INT TERM

# Clean stale sessions before launching
HAD_STALE=0
for proc in quickshell qs-native shoji-bar-4 swaybg swayfx sway Xwayland polybar fastcompmgr sxhkd bspwm termux-x11; do
  if pkill -x "$proc" 2>/dev/null; then
    HAD_STALE=1
  fi
done
if pkill -f "qs-native-go" 2>/dev/null; then
  HAD_STALE=1
fi
if pkill -f "com.termux.x11 ${DISPLAY}" 2>/dev/null; then
  HAD_STALE=1
fi
rm -f "$XDG_RUNTIME_DIR/.X11-unix/X${DISP_NUM}" "$XDG_RUNTIME_DIR/.X${DISP_NUM}-lock" "$XDG_RUNTIME_DIR"/wayland-* "$XDG_RUNTIME_DIR"/sway-ipc.* "$XDG_RUNTIME_DIR"/swayfx-evdev-kbd.sock "$XDG_RUNTIME_DIR"/shoji-bar-4.*.sock "$XDG_RUNTIME_DIR"/qs-native.dbus
if ! pgrep -x chrome >/dev/null 2>&1; then
  rm -f "$XDG_CONFIG_HOME/chromium/SingletonLock" "$XDG_CONFIG_HOME/chromium/SingletonSocket" "$XDG_CONFIG_HOME/chromium/SingletonCookie"
fi
[ "$HAD_STALE" -eq 1 ] && sleep 0.15

if ! command -v "$WM" >/dev/null 2>&1; then
  if [ "$WM" = "swayfx" ] && command -v sway >/dev/null 2>&1; then
    WM="sway"
  elif [ "$WM" = "sway" ] && command -v swayfx >/dev/null 2>&1; then
    WM="swayfx"
  else
    echo "[-] Neither swayfx nor sway is installed"
    exit 1
  fi
fi

export DESKTOP_WM="$WM"

if [ -n "$USER_RENDERER" ]; then
  export WLR_RENDERER="$USER_RENDERER"
elif [ "$WM" = "swayfx" ]; then
  export WLR_RENDERER="gles2"
else
  # pixman works across both termux-x11 and tgui (tgui R/B + Y-flip fixed via libtgui_fix.so)
  export WLR_RENDERER="pixman"
fi

if [ "$NATIVE_EGL" = "1" ]; then
  if [ ! -r /system/lib64/libEGL.so ] || [ ! -r /system/lib64/libGLESv2.so ]; then
    echo "[!] --native-egl: /system/lib64/lib{EGL,GLESv2}.so unavailable; falling back to standard --tgui" >&2
    NATIVE_EGL="0"
  elif [ "${SWAYFX_NATIVE_EGL_FORCE:-0}" != "1" ] && ! grep -aq "SWAYFX_NATIVE_EGL" "$HOME/.local/lib"/libwlroots*.so* 2>/dev/null; then
    echo "[!] --native-egl: patched wlroots runtime not found in ~/.local/lib (see docs/ARCHITECTURE.md); falling back to standard --tgui" >&2
    NATIVE_EGL="0"
  fi
fi

if [ "$NATIVE_EGL" = "1" ]; then
  export SWAYFX_NATIVE_EGL="1"
  export WLR_RENDERER="gles2"
  unset GALLIUM_DRIVER VK_DRIVER_FILES VK_ICD_FILENAMES MESA_LOADER_DRIVER_OVERRIDE
  export WLR_GLES2_NO_DMABUF="1"
  ANDROID_EGL_DIR="$HOME/.local/lib/android-egl"
  if [ ! -e "$ANDROID_EGL_DIR/libEGL.so.1" ] || [ ! -e "$ANDROID_EGL_DIR/libGLESv2.so.2" ]; then
    mkdir -p "$ANDROID_EGL_DIR"
    ln -sf /system/lib64/libEGL.so "$ANDROID_EGL_DIR/libEGL.so.1"
    ln -sf /system/lib64/libGLESv2.so "$ANDROID_EGL_DIR/libGLESv2.so.2"
  fi
elif [ "$WM" = "swayfx" ] || [ "$WLR_RENDERER" = "gles2" ]; then
  export GALLIUM_DRIVER="zink"
  export VK_DRIVER_FILES="${VK_DRIVER_FILES:-$PREFIX/share/vulkan/icd.d/panfrost_icd.aarch64.json}"
  export VK_ICD_FILENAMES="$VK_DRIVER_FILES"
  unset MESA_LOADER_DRIVER_OVERRIDE
  export WLR_GLES2_NO_DMABUF="1"
  if [ "$WM" != "swayfx" ]; then
    export LD_LIBRARY_PATH="$HOME/.local/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
  fi
fi

if command -v pulseaudio >/dev/null 2>&1; then
  pulseaudio --start --exit-idle-time=-1 >/dev/null 2>&1 &
fi

if [ "$WM" = "swayfx" ]; then
  WM_CMD="$WM -c $XDG_CONFIG_HOME/swayfx/config"
else
  WM_CMD="$WM -c $XDG_CONFIG_HOME/sway/config"
fi

if [ "$BACKEND" = "tgui" ]; then
  TGUI_SHIM="$HOME/.local/lib/libtgui_fix.so"
  EVDEV_SOCK="${SWAYFX_TGUI_EVDEV_SOCK:-$XDG_RUNTIME_DIR/swayfx-evdev-kbd.sock}"
  TGUI_ENV_ARGS=(
    "SWAYFX_TGUI_TOUCH_MODE=${TOUCH_MODE:-touch}"
    "SWAYFX_TGUI_EVDEV_SOCK=$EVDEV_SOCK"
  )
  if [ -f "$TGUI_SHIM" ]; then
    TGUI_ENV_ARGS+=("LD_PRELOAD=$TGUI_SHIM")
  fi
  if [ "$NATIVE_EGL" = "1" ]; then
    ANDROID_EGL_DIR="$HOME/.local/lib/android-egl"
    TGUI_ENV_ARGS+=("SWAYFX_ORIG_LD_LIBRARY_PATH=${LD_LIBRARY_PATH-__UNSET__}")
    TGUI_ENV_ARGS+=("LD_LIBRARY_PATH=$ANDROID_EGL_DIR${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}")
  fi
  if [ "${SWAYFX_TGUI_EVDEV_KBD:-1}" = "1" ] && [ -x "$HOME/.local/bin/tgui-evdev-kbd" ] && command -v su >/dev/null 2>&1; then
    su -c "'$HOME/.local/bin/tgui-evdev-kbd' '$EVDEV_SOCK' $$" >/dev/null 2>&1 &
  fi
  am start --user 0 -n com.termux.gui/.GUIActivity >/dev/null 2>&1 || true
  if [ "${#TGUI_ENV_ARGS[@]}" -gt 0 ]; then
    if command -v dbus-launch >/dev/null 2>&1; then
      # shellcheck disable=SC2086
      dbus-launch --exit-with-session env "${TGUI_ENV_ARGS[@]}" $WM_CMD
    else
      # shellcheck disable=SC2086
      env "${TGUI_ENV_ARGS[@]}" $WM_CMD
    fi
  else
    if command -v dbus-launch >/dev/null 2>&1; then
      # shellcheck disable=SC2086
      dbus-launch --exit-with-session $WM_CMD
    else
      # shellcheck disable=SC2086
      $WM_CMD
    fi
  fi
  exit $?
fi

# Optional root Desktop Boost: place GUI stack in Android top-app cgroups, pin to big cores,
# run compositor/Termux:X11 at low SCHED_FIFO (+RESET_ON_FORK), raise nice/uclamp/OOM guard,
# and tune Mali DVFS hysteresis (restored on exit).
apply_root_boost() {
  command -v su >/dev/null 2>&1 || return 0
  [ "$(su -c 'id -u' 2>/dev/null || true)" = "0" ] || return 0
  if [ ! -f "$MALI_STATE" ]; then
    local hl="" ps=""
    hl="$(su -c 'cat /sys/class/misc/mali0/device/highspeed_load 2>/dev/null || true' 2>/dev/null | tr -dc '0-9')"
    ps="$(su -c 'cat /sys/class/misc/mali0/device/polling_speed 2>/dev/null || true' 2>/dev/null | tr -dc '0-9')"
    if [ -n "$hl" ] || [ -n "$ps" ]; then
      printf 'orig_hl=%s\norig_ps=%s\n' "$hl" "$ps" > "$MALI_STATE" 2>/dev/null || true
    fi
  fi
  (
    sleep 2.5
    # shellcheck disable=SC2016
    su -c '
      max=0
      for f in /sys/devices/system/cpu/cpu[0-9]*/cpufreq/cpuinfo_max_freq; do
        [ -r "$f" ] || continue
        v=$(cat "$f" 2>/dev/null || echo 0)
        [ "$v" -gt "$max" ] && max="$v"
      done
      mask=0
      for d in /sys/devices/system/cpu/cpu[0-9]*; do
        f="$d/cpufreq/cpuinfo_max_freq"
        [ -r "$f" ] || continue
        v=$(cat "$f" 2>/dev/null || echo 0)
        if [ "$v" -eq "$max" ]; then
          idx="${d##*cpu}"
          mask=$((mask | (1 << idx)))
        fi
      done
      hex=$(printf "%x" "$mask")
      for p in $(pgrep -f "com\.termux\.x11|swayfx|sway|quickshell" 2>/dev/null); do
        [ -w /dev/cpuctl/top-app/cgroup.procs ] && echo "$p" > /dev/cpuctl/top-app/cgroup.procs 2>/dev/null || true
        [ -w /dev/cpuset/top-app/cgroup.procs ] && echo "$p" > /dev/cpuset/top-app/cgroup.procs 2>/dev/null || true
        [ "$mask" -gt 0 ] && taskset -ap "$hex" "$p" >/dev/null 2>&1 || true
        renice -n -10 -p "$p" >/dev/null 2>&1 || true
        [ -w "/proc/$p/task/$p/sched_util_min" ] && echo 160 > "/proc/$p/task/$p/sched_util_min" 2>/dev/null || true
        [ -w "/proc/$p/oom_score_adj" ] && echo -500 > "/proc/$p/oom_score_adj" 2>/dev/null || true
      done
      if [ -x /data/data/com.termux/files/usr/bin/chrt ]; then
        for p in $(pgrep -f "com\.termux\.x11|swayfx|sway" 2>/dev/null); do
          /data/data/com.termux/files/usr/bin/chrt -f -R -p 1 "$p" >/dev/null 2>&1 || true
        done
      fi
      [ -w /sys/class/misc/mali0/device/highspeed_load ] && echo 55 > /sys/class/misc/mali0/device/highspeed_load 2>/dev/null || true
      [ -w /sys/class/misc/mali0/device/polling_speed ] && echo 16 > /sys/class/misc/mali0/device/polling_speed 2>/dev/null || true
    ' >/dev/null 2>&1
  ) &
}

# Nested Wayland on Termux:X11
am start --user 0 -n com.termux.x11/com.termux.x11.MainActivity >/dev/null 2>&1 &
apply_root_boost
if command -v dbus-launch >/dev/null 2>&1; then
  termux-x11 "$DISPLAY" -xstartup "dbus-launch --exit-with-session $WM_CMD"
else
  termux-x11 "$DISPLAY" -xstartup "$WM_CMD"
fi
