const vscode = require('vscode');
const cp = require('child_process');
const path = require('path');
const fs = require('fs');

/** @type {vscode.DiagnosticCollection} */
let diagnosticCollection;
/** @type {vscode.OutputChannel} */
let outputChannel;

// Track active compilation processes and debounce timers per file URI
const activeProcesses = new Map();
const debounceTimers = new Map();

/**
 * Activates the extension.
 * @param {vscode.ExtensionContext} context
 */
function activate(context) {
    outputChannel = vscode.window.createOutputChannel('LSL Compiler & Optimizer');
    context.subscriptions.push(outputChannel);

    outputChannel.appendLine('LSL Compiler & Optimizer Extension Activated.');

    diagnosticCollection = vscode.languages.createDiagnosticCollection('lslparse');
    context.subscriptions.push(diagnosticCollection);

    // Watch for document changes (continuous linting as they type)
    context.subscriptions.push(
        vscode.workspace.onDidChangeTextDocument((event) => {
            const document = event.document;
            if (isLslDocument(document)) {
                const config = vscode.workspace.getConfiguration('lslparse');
                if (config.get('triggerOnChange')) {
                    triggerCompile(document, false);
                }
            }
        })
    );

    // Watch for document saves (optimizes and compiles to *.lslo)
    context.subscriptions.push(
        vscode.workspace.onDidSaveTextDocument((document) => {
            if (isLslDocument(document)) {
                const config = vscode.workspace.getConfiguration('lslparse');
                if (config.get('triggerOnSave')) {
                    triggerCompile(document, true);
                }
            }
        })
    );

    // Clear diagnostics when a document is closed
    context.subscriptions.push(
        vscode.workspace.onDidCloseTextDocument((document) => {
            diagnosticCollection.delete(document.uri);
            const uriStr = document.uri.toString();
            if (debounceTimers.has(uriStr)) {
                clearTimeout(debounceTimers.get(uriStr));
                debounceTimers.delete(uriStr);
            }
            if (activeProcesses.has(uriStr)) {
                activeProcesses.get(uriStr).kill();
                activeProcesses.delete(uriStr);
            }
        })
    );

    // Register a manual compile command
    context.subscriptions.push(
        vscode.commands.registerCommand('lslparse.compile', () => {
            const editor = vscode.window.activeTextEditor;
            if (editor && isLslDocument(editor.document)) {
                runCompile(editor.document, true);
            } else {
                vscode.window.showWarningMessage('No active LSL document to compile.');
            }
        })
    );
}

/**
 * Checks if a document is an LSL or LSLP file.
 * @param {vscode.TextDocument} document
 * @returns {boolean}
 */
function isLslDocument(document) {
    if (!document) return false;
    const ext = path.extname(document.fileName).toLowerCase();
    return ext === '.lsl' || ext === '.lslp' || document.languageId === 'lsl';
}

/**
 * Triggers document compilation with debounce for changes.
 * @param {vscode.TextDocument} document
 * @param {boolean} isSave
 */
function triggerCompile(document, isSave) {
    const uriStr = document.uri.toString();

    // Clear existing debounce timer
    if (debounceTimers.has(uriStr)) {
        clearTimeout(debounceTimers.get(uriStr));
        debounceTimers.delete(uriStr);
    }

    // Cancel active process for this document to avoid race conditions
    if (activeProcesses.has(uriStr)) {
        activeProcesses.get(uriStr).kill();
        activeProcesses.delete(uriStr);
    }

    if (isSave) {
        // Run immediately on save
        runCompile(document, true);
    } else {
        // Debounce on text change
        const config = vscode.workspace.getConfiguration('lslparse');
        const delay = config.get('debounceDelay') || 500;
        const timer = setTimeout(() => {
            runCompile(document, false);
        }, delay);
        debounceTimers.set(uriStr, timer);
    }
}

/**
 * Runs the lslparse compiler on the document.
 * @param {vscode.TextDocument} document
 * @param {boolean} isSave
 */
function runCompile(document, isSave) {
    const uriStr = document.uri.toString();
    const config = vscode.workspace.getConfiguration('lslparse');
    const pragmas = config.get('pragmas') || ['shrink-names', 'unused-params', 'merge-vars', 'auto-inline'];
    const configPath = config.get('executablePath') || './lslparse';

    // Resolve the workspace folder
    const workspaceFolder = vscode.workspace.getWorkspaceFolder(document.uri);
    const rootPath = workspaceFolder ? workspaceFolder.uri.fsPath : undefined;

    // Resolve executable path relative to the workspace root if needed
    let execPath = configPath;
    if (rootPath && !path.isAbsolute(configPath)) {
        const resolved = path.resolve(rootPath, configPath);
        if (fs.existsSync(resolved)) {
            execPath = resolved;
        }
    }

    // Output compile info to channel
    const actionLabel = isSave ? 'Saving & Compiling' : 'Linting';
    outputChannel.appendLine(`[Info - ${new Date().toLocaleTimeString()}] ${actionLabel} ${document.fileName}`);

    // Set up arguments
    const pragmaArg = `--pragma=${pragmas.join(',')}`;
    const args = [pragmaArg, `--path=${document.uri.fsPath}`];

    // Spawn lslparse
    const child = cp.spawn(execPath, args, {
        cwd: rootPath || path.dirname(document.uri.fsPath)
    });

    activeProcesses.set(uriStr, child);

    let stdout = '';
    let stderr = '';

    child.stdout.on('data', (data) => {
        stdout += data.toString();
    });

    child.stderr.on('data', (data) => {
        stderr += data.toString();
    });

    child.on('error', (err) => {
        activeProcesses.delete(uriStr);
        outputChannel.appendLine(`[Error - ${new Date().toLocaleTimeString()}] Failed to start lslparse: ${err.message}`);
        vscode.window.showErrorMessage(`Failed to run lslparse: ${err.message}. Please check the executable path in your settings.`);
    });

    child.on('close', (code) => {
        // Only proceed if this process was not killed/superseded
        if (activeProcesses.get(uriStr) !== child) {
            return;
        }
        activeProcesses.delete(uriStr);

        const diagnostics = [];
        const lines = stderr.split(/\r?\n/);
        
        // Match line/column syntax errors
        // Format options:
        // 1. Line <line>:<column> <error-message>
        // 2. <path>:<line>:<column> <error-message>
        const errorRegex = /^(?:Line\s+|(.+?):)?(\d+):(\d+)\s+(.*)$/;
        let hasSyntaxErrors = false;

        for (const line of lines) {
            if (!line.trim()) continue;

            const match = line.match(errorRegex);
            if (match) {
                hasSyntaxErrors = true;
                const lineNum = parseInt(match[2], 10);
                const colNum = parseInt(match[3], 10);
                const message = match[4];

                let range;
                try {
                    const lineText = document.lineAt(lineNum - 1);
                    if (colNum === 0) {
                        // Highlight the entire line
                        range = new vscode.Range(lineNum - 1, 0, lineNum - 1, lineText.text.length || 1);
                    } else {
                        // Highlight from column position to the end of the line
                        const startChar = Math.min(colNum, lineText.text.length);
                        range = new vscode.Range(lineNum - 1, startChar, lineNum - 1, lineText.text.length);
                    }
                } catch (e) {
                    // Fallback range if line is out of bounds
                    range = new vscode.Range(lineNum - 1, colNum, lineNum - 1, colNum + 1);
                }

                diagnostics.push(new vscode.Diagnostic(
                    range,
                    message,
                    vscode.DiagnosticSeverity.Error
                ));
            } else {
                // If there is any non-matching stderr output, log it
                outputChannel.appendLine(`[Compiler Stderr] ${line}`);
            }
        }

        // Apply diagnostics
        diagnosticCollection.set(document.uri, diagnostics);

        if (code === 0 && !hasSyntaxErrors) {
            outputChannel.appendLine(`[Success - ${new Date().toLocaleTimeString()}] Compilation successful.`);
            
            // If triggered by a save operation, write the optimized output to the *.lslo file
            if (isSave) {
                const outputFilePath = document.uri.fsPath.replace(/\.lslp?$/, '.lslo');
                const relativePath = rootPath ? path.relative(rootPath, document.fileName) : path.basename(document.fileName);
                const headerComment = `// Compiled from ${relativePath} on ${new Date().toString()}\n`;
                fs.writeFile(outputFilePath, headerComment + stdout, 'utf8', (err) => {
                    if (err) {
                        outputChannel.appendLine(`[Error - ${new Date().toLocaleTimeString()}] Failed to write ${outputFilePath}: ${err.message}`);
                        vscode.window.showErrorMessage(`Failed to write optimized file: ${err.message}`);
                    } else {
                        outputChannel.appendLine(`[Info - ${new Date().toLocaleTimeString()}] Wrote optimized file to ${outputFilePath}`);
                    }
                });
            }
        } else {
            outputChannel.appendLine(`[Failure - ${new Date().toLocaleTimeString()}] Compilation failed with exit code ${code}. Found ${diagnostics.length} errors.`);
        }
    });

    // Write the document text to stdin and close the input stream
    child.stdin.write(document.getText());
    child.stdin.end();
}

/**
 * Deactivates the extension.
 */
function deactivate() {
    // Clean up all running processes
    for (const child of activeProcesses.values()) {
        child.kill();
    }
    activeProcesses.clear();

    // Clean up all timers
    for (const timer of debounceTimers.values()) {
        clearTimeout(timer);
    }
    debounceTimers.clear();
}

module.exports = {
    activate,
    deactivate
};
