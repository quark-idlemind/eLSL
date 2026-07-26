# lslparse is now eLSL

The name **lslparse** is quite old and originally was the name of an LSL parser.
Since then it has grown to be a transpiler, optimizer, simulator, and editing
environment.  So now it is called **eLSL**.

## Name changes

### Commands

| Old Name  | New Name   |
|-----------|------------|
| lslparse  | elslc      |
| lslhelper | elslhelper |
| lslimport | elslimport |
| lslsim    | elslsim    |

`cmd/lslparse/` and its siblings are renamed to match, as are the `Makefile`
targets (`lslparse`, `lslparse/install`, ...) and the vscode extension, which is
currently packaged as `lslparse-vscode`.

`elslc` breaks the pattern of the other three -- they keep their old word with an
`e` in front -- deliberately: `elslparse` would carry the wrong word forward, and
the compiler is the one command whose name should say what it does.

### Per-user files

| Old Name                    | New Name                    |
|-----------------------------|-----------------------------|
| `$HOME/.lslrc`              | `$HOME/.config/elsl/elslrc` |
| `$HOME/.cache/lslparse/`    | `$HOME/.cache/elsl/`        |
| `$HOME/.local/share/lslparse/` | `$HOME/.local/share/elsl/` |
| `$XDG_CONFIG_HOME/lslparse/helper.conf` | `$XDG_CONFIG_HOME/elsl/helper.conf` |

Directory names are lowercase `elsl`.  Only the repository is spelled `eLSL`.

The cached definitions file inside the cache directory is `lsl_definitions.yaml`
and keeps that name: it holds Second Life's LSL definitions, not eLSL's.

### Environment variables

| Old Name              | New Name               |
|-----------------------|------------------------|
| `LSLPARSE`            | `ELSLC`                |
| `LSL_HELPER_CONFIG`   | `ELSL_HELPER_CONFIG`   |
| `LSL_HELPER_DATA`     | `ELSL_HELPER_DATA`     |
| `LSL_HELPER_LAUNCHER` | `ELSL_HELPER_LAUNCHER` |
| `LSL_HELPER_LOG`      | `ELSL_HELPER_LOG`      |
| `LSL_HELPER_TERMINAL` | `ELSL_HELPER_TERMINAL` |

## Configuration file search

A project-local rc file stays project-local: the directory walk from the current
directory upwards is unchanged, only the name changes.  The search order is:

1. `.elslrc`, walking up from the current directory
2. `$HOME/.config/elsl/elslrc`
3. `.lslrc`, walking up from the current directory (the old name)

The first hit wins, so a new-style file always beats an old-style one.  There is
no deprecation warning and no transition deadline -- there are two users, and the
old name can be dropped whenever it stops being useful.
