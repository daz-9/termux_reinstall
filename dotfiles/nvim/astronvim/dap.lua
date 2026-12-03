-- Use Termux's native lldb-dap (from the `lldb` package) instead of Mason's,
-- since Mason's prebuilt binaries (e.g. codelldb/cpptools) target glibc Linux.
---@type LazySpec
return {
  "mfussenegger/nvim-dap",
  config = function()
    local ok, astro_dap = pcall(require, "astronvim.plugins.configs.nvim-dap")
    if ok and type(astro_dap) == "function" then astro_dap() end

    local dap = require("dap")

    local lldb_dap = vim.fn.exepath("lldb-dap")
    if lldb_dap == "" then
      lldb_dap = (vim.env.PREFIX or "/data/data/com.termux/files/usr") .. "/bin/lldb-dap"
    end

    dap.adapters.lldb = {
      type = "executable",
      command = lldb_dap,
      name = "lldb",
    }
    dap.adapters["lldb-dap"] = dap.adapters.lldb

    local function find_xmake_binary()
      local cwd = vim.fn.getcwd()
      if vim.fn.filereadable(cwd .. "/xmake.lua") ~= 1 then return nil end

      local lua_expr = 'import("core.project.config"); import("core.project.project"); '
        .. "config.load(); "
        .. "for _, t in pairs(project.targets()) do "
        .. "if t:is_binary() then print(t:targetfile()) end end"
      local lines = vim.fn.systemlist({ "xmake", "l", "-c", lua_expr })
      if vim.v.shell_error ~= 0 or type(lines) ~= "table" then return nil end

      for _, raw in ipairs(lines) do
        local path = raw:gsub("\27%[[0-9;]*[a-zA-Z]", ""):match("^%s*(.-)%s*$")
        if path and path ~= "" then
          local full = path:sub(1, 1) == "/" and path or (cwd .. "/" .. path)
          if vim.fn.executable(full) == 1 then return full end
        end
      end
      return nil
    end

    local function prompt_executable(default_path)
      local path = vim.fn.input("Path to executable: ", default_path or (vim.fn.getcwd() .. "/"), "file")
      if not path or path == "" then return dap.ABORT end
      return path
    end

    local function xmake_build_and_program()
      local cwd = vim.fn.getcwd()
      if vim.fn.filereadable(cwd .. "/xmake.lua") == 1 then
        local out = vim.fn.system("xmake f -q -m debug --policies= && xmake build")
        if vim.v.shell_error ~= 0 then
          vim.notify("xmake debug build failed:\n" .. out, vim.log.levels.ERROR)
          return dap.ABORT
        end
        return find_xmake_binary() or prompt_executable()
      end
      return prompt_executable()
    end

    local c_configs = {
      {
        name = "Launch (xmake debug build)",
        type = "lldb",
        request = "launch",
        program = xmake_build_and_program,
        cwd = "${workspaceFolder}",
        stopOnEntry = false,
        args = {},
        runInTerminal = false,
      },
      {
        name = "Launch executable",
        type = "lldb",
        request = "launch",
        program = function() return prompt_executable(find_xmake_binary()) end,
        cwd = "${workspaceFolder}",
        stopOnEntry = false,
        args = {},
        runInTerminal = false,
      },
      {
        name = "Launch executable (with args)",
        type = "lldb",
        request = "launch",
        program = function() return prompt_executable(find_xmake_binary()) end,
        cwd = "${workspaceFolder}",
        stopOnEntry = false,
        args = function() return vim.split(vim.fn.input("Arguments: "), "%s+", { trimempty = true }) end,
        runInTerminal = false,
      },
      {
        name = "Attach to process",
        type = "lldb",
        request = "attach",
        pid = require("dap.utils").pick_process,
        cwd = "${workspaceFolder}",
      },
    }

    dap.configurations.c = c_configs
    dap.configurations.cpp = c_configs
    dap.configurations.rust = c_configs
  end,
}
