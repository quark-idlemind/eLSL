const vscode = require('vscode');
const cp = require('child_process');
const path = require('path');
const fs = require('fs');

/** @type {vscode.DiagnosticCollection} */
let diagnosticCollection;
/** @type {vscode.OutputChannel} */
let outputChannel;
/** @type {vscode.OutputChannel} */
let elslsimOutputChannel;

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

    elslsimOutputChannel = vscode.window.createOutputChannel('elslsim');
    context.subscriptions.push(elslsimOutputChannel);

    outputChannel.appendLine('LSL Compiler & Optimizer Extension Activated.');

    diagnosticCollection = vscode.languages.createDiagnosticCollection('elslc');
    context.subscriptions.push(diagnosticCollection);

    // Watch for document changes (continuous linting as they type)
    context.subscriptions.push(
        vscode.workspace.onDidChangeTextDocument((event) => {
            const document = event.document;
            if (isLslDocument(document)) {
                const config = vscode.workspace.getConfiguration('elslc');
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
                const config = vscode.workspace.getConfiguration('elslc');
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
        vscode.commands.registerCommand('elslc.compile', () => {
            const editor = vscode.window.activeTextEditor;
            if (editor && isLslDocument(editor.document)) {
                runCompile(editor.document, true);
            } else {
                vscode.window.showWarningMessage('No active LSL document to compile.');
            }
        })
    );

    // Register "Run with elslsim" command
    context.subscriptions.push(
        vscode.commands.registerCommand('elslc.runElslsim', (uri) => {
            let targetUri = uri;
            if (!targetUri && vscode.window.activeTextEditor) {
                targetUri = vscode.window.activeTextEditor.document.uri;
            }
            if (targetUri && isLslOrLsloPath(targetUri.fsPath)) {
                runElslsim(targetUri);
            } else {
                vscode.window.showWarningMessage('No LSL or LSLO file selected to run with elslsim.');
            }
        })
    );
}

/**
 * Checks if a file path is an LSL, LSLP, or LSLO file.
 * @param {string} filePath
 * @returns {boolean}
 */
function isLslOrLsloPath(filePath) {
    if (!filePath) return false;
    const ext = path.extname(filePath).toLowerCase();
    return ext === '.lsl' || ext === '.lslp' || ext === '.lslo';
}

/**
 * Checks if a document is an LSL or LSLP source file for compilation/linting.
 * @param {vscode.TextDocument} document
 * @returns {boolean}
 */
function isLslDocument(document) {
    if (!document) return false;
    const ext = path.extname(document.fileName).toLowerCase();
    return ext === '.lsl' || ext === '.lslp';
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
        const config = vscode.workspace.getConfiguration('elslc');
        const delay = config.get('debounceDelay') || 500;
        const timer = setTimeout(() => {
            runCompile(document, false);
        }, delay);
        debounceTimers.set(uriStr, timer);
    }
}

/**
 * Runs the elslc compiler on the document.
 * @param {vscode.TextDocument} document
 * @param {boolean} isSave
 */
function runCompile(document, isSave) {
    const uriStr = document.uri.toString();
    const config = vscode.workspace.getConfiguration('elslc');
    const pragmas = config.get('pragmas') || ['shrink-names', 'unused-params', 'merge-vars', 'auto-inline'];
    const configPath = config.get('executablePath') || './elslc';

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

    // Spawn elslc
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
        outputChannel.appendLine(`[Error - ${new Date().toLocaleTimeString()}] Failed to start elslc: ${err.message}`);
        vscode.window.showErrorMessage(`Failed to run elslc: ${err.message}. Please check the executable path in your settings.`);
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
 * Compiles an LSL/LSLP file using elslc and updates its corresponding .lslo file on disk.
 * @param {vscode.Uri} lslUri
 * @returns {Promise<string|null>} Resolves to the .lslo file path if compilation succeeded, or null on failure.
 */
function compileLslFile(lslUri) {
    return new Promise((resolve) => {
        const config = vscode.workspace.getConfiguration('elslc');
        const pragmas = config.get('pragmas') || ['shrink-names', 'unused-params', 'merge-vars', 'auto-inline'];
        const configPath = config.get('executablePath') || './elslc';

        const workspaceFolder = vscode.workspace.getWorkspaceFolder(lslUri);
        const rootPath = workspaceFolder ? workspaceFolder.uri.fsPath : undefined;

        let execPath = configPath;
        if (rootPath && !path.isAbsolute(configPath)) {
            const resolved = path.resolve(rootPath, configPath);
            if (fs.existsSync(resolved)) {
                execPath = resolved;
            }
        }

        const lslPath = lslUri.fsPath;
        const lsloPath = lslPath.replace(/\.lslp?$/, '.lslo');
        const relativePath = rootPath ? path.relative(rootPath, lslPath) : path.basename(lslPath);

        // Check if document is open in editor to get latest text, otherwise read from disk
        let fileContent = null;
        const openDoc = vscode.workspace.textDocuments.find(doc => doc.uri.fsPath === lslPath);
        if (openDoc) {
            fileContent = openDoc.getText();
        } else {
            try {
                fileContent = fs.readFileSync(lslPath, 'utf8');
            } catch (err) {
                outputChannel.appendLine(`[Error - ${new Date().toLocaleTimeString()}] Cannot read ${lslPath}: ${err.message}`);
                return resolve(null);
            }
        }

        outputChannel.appendLine(`[Info - ${new Date().toLocaleTimeString()}] Compiling ${relativePath} before elslsim run...`);

        const pragmaArg = `--pragma=${pragmas.join(',')}`;
        const args = [pragmaArg, `--path=${lslPath}`];

        const child = cp.spawn(execPath, args, {
            cwd: rootPath || path.dirname(lslPath)
        });

        let stdout = '';
        let stderr = '';

        child.stdout.on('data', (data) => {
            stdout += data.toString();
        });

        child.stderr.on('data', (data) => {
            stderr += data.toString();
        });

        child.on('error', (err) => {
            outputChannel.appendLine(`[Error - ${new Date().toLocaleTimeString()}] Failed to start elslc: ${err.message}`);
            vscode.window.showErrorMessage(`Failed to run elslc: ${err.message}. Please check executablePath in settings.`);
            resolve(null);
        });

        child.on('close', (code) => {
            const diagnostics = [];
            const lines = stderr.split(/\r?\n/);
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
                        if (openDoc) {
                            const lineText = openDoc.lineAt(lineNum - 1);
                            const startChar = colNum === 0 ? 0 : Math.min(colNum, lineText.text.length);
                            range = new vscode.Range(lineNum - 1, startChar, lineNum - 1, lineText.text.length);
                        } else {
                            range = new vscode.Range(lineNum - 1, colNum, lineNum - 1, colNum + 1);
                        }
                    } catch (e) {
                        range = new vscode.Range(lineNum - 1, colNum, lineNum - 1, colNum + 1);
                    }

                    diagnostics.push(new vscode.Diagnostic(range, message, vscode.DiagnosticSeverity.Error));
                } else {
                    outputChannel.appendLine(`[Compiler Stderr] ${line}`);
                }
            }

            diagnosticCollection.set(lslUri, diagnostics);

            if (code === 0 && !hasSyntaxErrors) {
                outputChannel.appendLine(`[Success - ${new Date().toLocaleTimeString()}] Compilation successful.`);
                const headerComment = `// Compiled from ${relativePath} on ${new Date().toString()}\n`;
                try {
                    fs.writeFileSync(lsloPath, headerComment + stdout, 'utf8');
                    outputChannel.appendLine(`[Info - ${new Date().toLocaleTimeString()}] Wrote optimized file to ${lsloPath}`);
                    resolve(lsloPath);
                } catch (err) {
                    outputChannel.appendLine(`[Error - ${new Date().toLocaleTimeString()}] Failed to write ${lsloPath}: ${err.message}`);
                    vscode.window.showErrorMessage(`Failed to write optimized file: ${err.message}`);
                    resolve(null);
                }
            } else {
                outputChannel.appendLine(`[Failure - ${new Date().toLocaleTimeString()}] Compilation failed with exit code ${code}. Found ${diagnostics.length} errors.`);
                resolve(null);
            }
        });

        child.stdin.write(fileContent);
        child.stdin.end();
    });
}

/**
 * Runs elslsim on the target file (compiling .lsl/.lslp to .lslo first if applicable).
 * @param {vscode.Uri} targetUri
 */
async function runElslsim(targetUri) {
    const fsPath = targetUri.fsPath;
    const ext = path.extname(fsPath).toLowerCase();

    let lsloPath = null;
    let sourceLslUri = null;

    if (ext === '.lsl' || ext === '.lslp') {
        sourceLslUri = targetUri;
    } else if (ext === '.lslo') {
        lsloPath = fsPath;
        const potentialLsl = fsPath.replace(/\.lslo$/, '.lsl');
        const potentialLslp = fsPath.replace(/\.lslo$/, '.lslp');
        if (fs.existsSync(potentialLsl)) {
            sourceLslUri = vscode.Uri.file(potentialLsl);
        } else if (fs.existsSync(potentialLslp)) {
            sourceLslUri = vscode.Uri.file(potentialLslp);
        }
    }

    // If an LSL source file exists, compile it first via elslc to update the .lslo file
    if (sourceLslUri) {
        elslsimOutputChannel.show(true);
        elslsimOutputChannel.appendLine(`[Info] Compiling ${path.basename(sourceLslUri.fsPath)} with elslc...`);
        const compiledLslo = await compileLslFile(sourceLslUri);
        if (!compiledLslo) {
            elslsimOutputChannel.appendLine(`[Error] Compilation failed. Could not run elslsim.`);
            return;
        }
        lsloPath = compiledLslo;
    }

    if (!lsloPath || !fs.existsSync(lsloPath)) {
        vscode.window.showErrorMessage(`Cannot find .lslo file to run: ${lsloPath || fsPath}`);
        return;
    }

    // Execute elslsim on the resolved .lslo file
    const config = vscode.workspace.getConfiguration('elslc');
    const configPath = config.get('elslsimExecutablePath') || './elslsim';

    const workspaceFolder = vscode.workspace.getWorkspaceFolder(targetUri);
    const rootPath = workspaceFolder ? workspaceFolder.uri.fsPath : undefined;

    let execPath = configPath;
    if (rootPath && !path.isAbsolute(configPath)) {
        const resolved = path.resolve(rootPath, configPath);
        if (fs.existsSync(resolved)) {
            execPath = resolved;
        }
    }

    const relPath = rootPath ? path.relative(rootPath, lsloPath) : path.basename(lsloPath);

    elslsimOutputChannel.show(true);
    elslsimOutputChannel.appendLine(`[Running] ${execPath} "${relPath}"`);

    const child = cp.spawn(execPath, [lsloPath], {
        cwd: rootPath || path.dirname(lsloPath)
    });

    child.stdout.on('data', (data) => {
        elslsimOutputChannel.append(data.toString());
    });

    child.stderr.on('data', (data) => {
        elslsimOutputChannel.append(data.toString());
    });

    child.on('error', (err) => {
        elslsimOutputChannel.appendLine(`[Error - ${new Date().toLocaleTimeString()}] Failed to start elslsim: ${err.message}`);
        vscode.window.showErrorMessage(`Failed to run elslsim: ${err.message}. Please check elslc.elslsimExecutablePath in settings.`);
    });

    child.on('close', (code) => {
        elslsimOutputChannel.appendLine(`\n[Done] exited with code=${code}\n`);
    });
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
