-- Hyprland Lua configuration
-- System: Samsung Galaxy Tab S9 FE+ (SM-X610) — Exynos 1380 / Mali-G68 MC5
-- Display: 12.4" 2560x1600 @ 60Hz (SDR, XRGB8888, scale 2 -> 1280x800 logical)
-- Theme: Catppuccin Mocha | Keybinds: i3 / SwayFX style (ALT mainMod)


------------------
---- MONITORS ----
------------------

-- 1:1 native 2560x1600 on ANDROID-1 (uses preferred refresh rate from hypr-android --hz 90|60)
hl.monitor({
    output   = "ANDROID-1",
    mode     = "preferred",
    position = "0x0",
    scale    = 1,
})


---------------------
---- MY PROGRAMS ----
---------------------

local terminal    = "foot"
local altTerminal = "xfce4-terminal"
local menu        = "rofi -show drun"
local windowMenu  = "rofi -show window"


-------------------
---- AUTOSTART ----
-------------------

hl.on("hyprland.start", function ()
    -- Force scale 1 after ANDROID-1 attaches (Android output inits at scale 2,
    -- and CMonitorRuleManager skips re-applying scale 1 unless the value changes)
    hl.exec_cmd([[sh -c 'sleep 0.3 && hyprctl eval '\''hl.monitor({ output = "ANDROID-1", mode = "preferred", position = "0x0", scale = 1.25 })'\'' && hyprctl eval '\''hl.monitor({ output = "ANDROID-1", mode = "preferred", position = "0x0", scale = 1 })'\''']])

    -- Wallpaper (matching ~/.config/sway/config)
    hl.exec_cmd([[sh -c '[ -f "$HOME/.local/share/wallpapers/wallpaper.jpg" ] && pkill -x swaybg 2>/dev/null; [ -f "$HOME/.local/share/wallpapers/wallpaper.jpg" ] && swaybg -i "$HOME/.local/share/wallpapers/wallpaper.jpg" -m fill &']])

    -- Native Wayland Shell (Quickshell)
    hl.exec_cmd([[sh -c '[ -x "$HOME/.config/quickshell/launch-wayland.sh" ] && "$HOME/.config/quickshell/launch-wayland.sh" &']])
end)


-------------------------------
---- ENVIRONMENT VARIABLES ----
-------------------------------

hl.env("XCURSOR_SIZE", "24")
hl.env("HYPRCURSOR_SIZE", "24")


-----------------------
---- LOOK AND FEEL ----
-----------------------

-- Catppuccin Mocha palette (matching Quickshell left bar & ~/.config/sway/config)
hl.config({
    general = {
        gaps_in  = 6,
        gaps_out = 12,

        border_size = 2,

        col = {
            active_border   = { colors = {"rgba(cba6f7ee)", "rgba(89b4faee)"}, angle = 45 }, -- Mauve -> Blue
            inactive_border = "rgba(313244aa)",                                               -- Surface0
        },

        -- Handy on a 12.4" tablet with touch/stylus/mouse
        resize_on_border = true,
        allow_tearing    = false,

        layout = "dwindle",
    },

    decoration = {
        rounding       = 24, -- Matches Quickshell qs-dock (radius: 24)
        rounding_power = 2,

        active_opacity   = 1.0,
        inactive_opacity = 1.0,

        shadow = {
            enabled = false,
        },

        -- Static Dual Kawase wallpaper-only blur (matching SwayFX blur_xray + passes 2 + radius 5)
        blur = {
            enabled           = true,
            size              = 5,
            passes            = 2,
            new_optimizations = true,
            xray              = true,
            ignore_opacity    = true,
            vibrancy          = 0.0,
        },
    },

    animations = {
        enabled = true,
    },
})

-- Curves and springs
hl.curve("easeOutQuint",   { type = "bezier", points = { {0.23, 1},    {0.32, 1}    } })
hl.curve("easeInOutCubic", { type = "bezier", points = { {0.65, 0.05}, {0.36, 1}    } })
hl.curve("linear",         { type = "bezier", points = { {0, 0},       {1, 1}       } })
hl.curve("almostLinear",   { type = "bezier", points = { {0.5, 0.5},   {0.75, 1}    } })
hl.curve("quick",          { type = "bezier", points = { {0.15, 0},    {0.1, 1}     } })
hl.curve("easy",           { type = "spring", mass = 1, stiffness = 238.1191, damping = 24.21279333 })

hl.animation({ leaf = "global",        enabled = true, speed = 10,   bezier = "default" })
hl.animation({ leaf = "border",        enabled = true, speed = 5.39, bezier = "easeOutQuint" })
hl.animation({ leaf = "windows",       enabled = true, speed = 4.79, spring = "easy" })
hl.animation({ leaf = "windowsIn",     enabled = true, speed = 4.1,  spring = "easy",         style = "popin 87%" })
hl.animation({ leaf = "windowsOut",    enabled = true, speed = 1.49, bezier = "linear",       style = "popin 87%" })
hl.animation({ leaf = "fadeIn",        enabled = true, speed = 1.73, bezier = "almostLinear" })
hl.animation({ leaf = "fadeOut",       enabled = true, speed = 1.46, bezier = "almostLinear" })
hl.animation({ leaf = "fade",          enabled = true, speed = 3.03, bezier = "quick" })
hl.animation({ leaf = "layers",        enabled = true, speed = 3.8, bezier = "easeOutQuint" })
hl.animation({ leaf = "layersIn",      enabled = true, speed = 3.8, bezier = "easeOutQuint", style = "slide left" })
hl.animation({ leaf = "layersOut",     enabled = true, speed = 2.6, bezier = "easeOutQuint", style = "slide left" })
hl.animation({ leaf = "fadeLayersIn",  enabled = true, speed = 2.5, bezier = "almostLinear" })
hl.animation({ leaf = "fadeLayersOut", enabled = true, speed = 2.0, bezier = "almostLinear" })
hl.animation({ leaf = "workspaces",    enabled = true, speed = 1.94, bezier = "almostLinear", style = "fade" })
hl.animation({ leaf = "workspacesIn",  enabled = true, speed = 1.21, bezier = "almostLinear", style = "fade" })
hl.animation({ leaf = "workspacesOut", enabled = true, speed = 1.94, bezier = "almostLinear", style = "fade" })
hl.animation({ leaf = "zoomFactor",    enabled = true, speed = 7,    bezier = "quick" })

-- Layouts
hl.config({
    dwindle = {
        preserve_split = true,
    },
    master = {
        new_status = "master",
    },
    scrolling = {
        fullscreen_on_one_column = true,
    },
})


----------------
----  MISC  ----
----------------

hl.config({
    misc = {
        force_default_wallpaper = 0,
        disable_hyprland_logo   = true,
    },
    layers = {
        allow_new_top_layers_over_existing_fullscreen = true,
    },
})


---------------
---- INPUT ----
---------------

hl.config({
    input = {
        kb_layout  = "us",
        kb_variant = "",
        kb_model   = "",
        kb_options = "",
        kb_rules   = "",

        follow_mouse = 1,
        sensitivity  = 0,

        touchpad = {
            natural_scroll = false,
        },
    },
})

hl.gesture({
    fingers   = 3,
    direction = "horizontal",
    action    = "workspace",
})


---------------------
---- KEYBINDINGS ----
---------------------

-- i3 / SwayFX style keybinds (Mod1 = ALT, matching ~/.config/sway/config)
local mainMod = "ALT"

-- Terminal & Launchers
hl.bind(mainMod .. " + Return",         hl.dsp.exec_cmd(terminal))
hl.bind("SUPER + Return",               hl.dsp.exec_cmd(terminal))
hl.bind(mainMod .. " + SHIFT + Return", hl.dsp.exec_cmd(altTerminal))
hl.bind(mainMod .. " + D",              hl.dsp.exec_cmd(menu))
hl.bind("SUPER + D",                    hl.dsp.exec_cmd(menu))
hl.bind(mainMod .. " + Tab",            hl.dsp.exec_cmd(windowMenu))

-- Window Controls
hl.bind(mainMod .. " + Q",              hl.dsp.window.close())
hl.bind(mainMod .. " + SHIFT + Q",      hl.dsp.window.close())
hl.bind(mainMod .. " + F",              hl.dsp.window.fullscreen({ mode = "fullscreen" }))
hl.bind(mainMod .. " + SHIFT + space",  hl.dsp.window.float({ action = "toggle" }))
hl.bind(mainMod .. " + E",              hl.dsp.layout("togglesplit"))

-- Focus (hjkl + arrow keys)
hl.bind(mainMod .. " + H",              hl.dsp.focus({ direction = "left" }))
hl.bind(mainMod .. " + J",              hl.dsp.focus({ direction = "down" }))
hl.bind(mainMod .. " + K",              hl.dsp.focus({ direction = "up" }))
hl.bind(mainMod .. " + L",              hl.dsp.focus({ direction = "right" }))
hl.bind(mainMod .. " + left",           hl.dsp.focus({ direction = "left" }))
hl.bind(mainMod .. " + down",           hl.dsp.focus({ direction = "down" }))
hl.bind(mainMod .. " + up",             hl.dsp.focus({ direction = "up" }))
hl.bind(mainMod .. " + right",          hl.dsp.focus({ direction = "right" }))

-- Move active window (SHIFT + hjkl + arrow keys)
hl.bind(mainMod .. " + SHIFT + H",      hl.dsp.window.move({ direction = "left" }))
hl.bind(mainMod .. " + SHIFT + J",      hl.dsp.window.move({ direction = "down" }))
hl.bind(mainMod .. " + SHIFT + K",      hl.dsp.window.move({ direction = "up" }))
hl.bind(mainMod .. " + SHIFT + L",      hl.dsp.window.move({ direction = "right" }))
hl.bind(mainMod .. " + SHIFT + left",   hl.dsp.window.move({ direction = "left" }))
hl.bind(mainMod .. " + SHIFT + down",   hl.dsp.window.move({ direction = "down" }))
hl.bind(mainMod .. " + SHIFT + up",     hl.dsp.window.move({ direction = "up" }))
hl.bind(mainMod .. " + SHIFT + right",  hl.dsp.window.move({ direction = "right" }))

-- Workspaces 1-10
for i = 1, 10 do
    local key = i % 10 -- 10 maps to key 0
    hl.bind(mainMod .. " + " .. key,         hl.dsp.focus({ workspace = i }))
    hl.bind(mainMod .. " + SHIFT + " .. key, hl.dsp.window.move({ workspace = i }))
end

-- Quickshell Drawers (matching ~/.config/sway/config)
hl.bind(mainMod .. " + S", hl.dsp.exec_cmd("$HOME/.local/bin/qs-native-go ui toggle-quicksettings"))
hl.bind(mainMod .. " + N", hl.dsp.exec_cmd("$HOME/.local/bin/qs-native-go ui toggle-notifications"))
hl.bind(mainMod .. " + A", hl.dsp.exec_cmd("$HOME/.local/bin/qs-native-go ui toggle-widgets"))

-- Reload / Exit
hl.bind(mainMod .. " + SHIFT + R", hl.dsp.exec_cmd("hyprctl reload"))
hl.bind(mainMod .. " + SHIFT + E", hl.dsp.exit())

-- Scroll through existing workspaces with mainMod + scroll
hl.bind(mainMod .. " + mouse_down", hl.dsp.focus({ workspace = "e+1" }))
hl.bind(mainMod .. " + mouse_up",   hl.dsp.focus({ workspace = "e-1" }))

-- Move/resize windows with mainMod + LMB/RMB and dragging
hl.bind(mainMod .. " + mouse:272", hl.dsp.window.drag(),   { mouse = true })
hl.bind(mainMod .. " + mouse:273", hl.dsp.window.resize(), { mouse = true })

-- Audio multimedia keys (PipeWire / WirePlumber)
hl.bind("XF86AudioRaiseVolume", hl.dsp.exec_cmd("wpctl set-volume -l 1 @DEFAULT_AUDIO_SINK@ 5%+"), { locked = true, repeating = true })
hl.bind("XF86AudioLowerVolume", hl.dsp.exec_cmd("wpctl set-volume @DEFAULT_AUDIO_SINK@ 5%-"),      { locked = true, repeating = true })
hl.bind("XF86AudioMute",        hl.dsp.exec_cmd("wpctl set-mute @DEFAULT_AUDIO_SINK@ toggle"),     { locked = true, repeating = true })
hl.bind("XF86AudioMicMute",     hl.dsp.exec_cmd("wpctl set-mute @DEFAULT_AUDIO_SOURCE@ toggle"),   { locked = true, repeating = true })


--------------------------------
---- WINDOWS AND WORKSPACES ----
--------------------------------

hl.layer_rule({
    name         = "quickshell-bar-blur",
    match        = { namespace = "^qs-bar$" },
    blur         = true,
    ignore_alpha = 0.2,
    no_anim      = true,
})

hl.layer_rule({
    name         = "quickshell-dock-blur",
    match        = { namespace = "^qs-dock$" },
    blur         = true,
    ignore_alpha = 0.2,
    no_anim      = true,
})

hl.layer_rule({
    name    = "quickshell-backdrop",
    match   = { namespace = "^qs-backdrop$" },
    blur    = false,
    no_anim = true,
})

hl.layer_rule({
    name  = "quickshell-drawer-no-blur",
    match = { namespace = "^qs-drawer$" },
    blur  = false,
})

hl.layer_rule({
    name  = "quickshell-overlay-no-blur",
    match = { namespace = "^qs-overlay$" },
    blur  = false,
})

hl.layer_rule({
    name      = "quickshell-session-anim",
    match     = { namespace = "^qs-session$" },
    blur      = false,
    animation = "slide bottom",
})

hl.window_rule({
    name    = "quickshell-no-anim-win",
    match   = { class = "^(quickshell|org\\.quickshell)" },
    no_anim = true,
})

hl.window_rule({
    name  = "suppress-maximize-events",
    match = { class = ".*" },

    suppress_event = "maximize",
})

hl.window_rule({
    -- Fix dragging issues with XWayland
    name  = "fix-xwayland-drags",
    match = {
        class      = "^$",
        title      = "^$",
        xwayland   = true,
        float      = true,
        fullscreen = false,
        pin        = false,
    },

    no_focus = true,
})
