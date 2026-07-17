# LSL Compiler & Optimizer

A VS Code extension that continuously compiles, optimizes, and lints Linden Scripting Language (LSL) scripts using `lslparse`.

## Features

- **Continuous Syntax Linting (Real-time)**: Pipes your active editor code to `lslparse` as you type (with a 500ms debounce) and displays syntax errors as red squiggly lines in the editor.
- **Save to Compile**: Automatically compiles your code on save and writes the optimized script to a corresponding `*.lslo` file in the same directory.
- **Output Logging**: Provides an output channel (`LSL Compiler & Optimizer`) to view compiler messages, execution logs, and output file writes.

## Configuration

You can configure this extension in your VS Code settings under `LSL Parse Configuration`:

- `lslparse.executablePath`: Path to your `lslparse` executable. By default, it looks for `./lslparse` in your workspace root, or `lslparse` in your system `PATH`.
- `lslparse.pragmas`: Array of optimization pragmas. Defaults to `["shrink-names", "unused-params", "merge-vars", "auto-inline"]`.
- `lslparse.triggerOnSave`: Automatically compile on save and write `*.lslo` (Default: `true`).
- `lslparse.triggerOnChange`: Run real-time linting as you type (Default: `true`).
- `lslparse.debounceDelay`: Debounce delay in milliseconds before triggering compile on change (Default: `500`).

## Local Installation

To install and use this extension in your primary VS Code environment:

### macOS / Linux
Run the following command in your terminal to symlink or copy this extension folder into your VS Code extensions directory:

```bash
ln -s "$HOME/Projects/lslparse/vscode" "$HOME/.vscode/extensions/lslparse-vscode"
```

Or copy the folder:

```bash
cp -R "$HOME/Projects/lslparse/vscode" "$HOME/.vscode/extensions/lslparse-vscode"
```

### Windows (PowerShell)
```powershell
New-Item -ItemType SymbolLink -Path "$Home\.vscode\extensions\lslparse-vscode" -Target "C:\path\to\lslparse\vscode"
```

After doing this, restart VS Code to activate the extension.

## Packaging as a VSIX Bundle

If you want to package the extension into a `.vsix` file to install it on other computers:

1. Open your terminal in the `vscode` directory.
2. Run the packaging command using `npx` (which downloads and runs the official `@vscode/vsce` package manager tool):
   ```bash
   npx @vscode/vsce package --allow-missing-repository --skip-license
   ```
3. This will create a file named `lslparse-vscode-0.1.0.vsix` in the directory.

### Installing the VSIX file on other computers:
- **Via VS Code GUI**: Open VS Code -> Extensions View (`Cmd+Shift+X` or `Ctrl+Shift+X`) -> click the `...` menu in the upper-right corner -> select **Install from VSIX...** -> choose the `.vsix` file.
- **Via Command Line**: Run:
  ```bash
  code --install-extension lslparse-vscode-0.1.0.vsix
  ```
