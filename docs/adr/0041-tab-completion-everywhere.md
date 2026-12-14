# 0041. Tab completion that reaches every user and every argument, grouped help

## Context

`sqd completion bash|zsh|fish` (ADR-0038) printed cobra's script, and the command level
completed with a description of each command. Two gaps kept it from helping:

- **Nobody had it.** The script had to be added to the shell's startup file by hand, from a
  paragraph of the getting-started guide; `sqd init`, which already writes the PATH line, did
  not offer it, and the script registered only `sqd`, not `squadrn`.
- **Arguments and flag values completed nothing.** Only `sqd use` offered names. Everywhere
  else cobra answered with its default directive, so the shell offered file names: `sqd
  account show <Tab>` listed the files of the current folder instead of the accounts.

`sqd --help` listed sixteen commands alphabetically, so the few used every day sat among the
setup commands.

## Decision

1. **`sqd init` offers the completion line** after the PATH line, in the same startup file
   (zsh `.zshrc` in `ZDOTDIR` when set; bash `.bash_profile` on macOS, `.bashrc` on Linux),
   asked separately, marked `# added by squadrn`, recorded in the manifest and removed by
   `sqd self uninstall`. Without a terminal or `--yes` it prints the line, as for PATH. The
   line does nothing when `sqd` is not on `PATH` or the shell's completion system is not
   loaded, so a shell without them starts without an error:
   - zsh: `command -v sqd >/dev/null && (( $+functions[compdef] )) && eval "$(sqd completion zsh)"`
   - bash: `command -v sqd >/dev/null && declare -F _get_comp_words_by_ref >/dev/null && eval "$(sqd completion bash)"`;
     cobra's bash script needs the bash-completion package. `eval` and not `source <(…)`,
     which the bash 3.2 of macOS ignores.
   - fish is not edited: init prints `sqd completion fish > ~/.config/fish/completions/sqd.fish`.

   A line that already holds `sqd completion`, as users wrote from the guide, counts as
   present. Running `sqd init` again adds only what is missing, so an existing machine gets
   the line the same way.
2. **The script completes `squadrn` too**: `compdef _sqd sqd squadrn`, `complete … sqd
   squadrn`, `complete -c squadrn --wraps sqd`. Each script asks the program it was called
   as, so `squadrn __complete` answers.
3. **Every argument and every flag that takes a value completes**:

   | Where | Offers |
   |---|---|
   | `account show/login/logout <name>` | accounts, described `agent · plan · workspaces` |
   | `account purge <name>` | account folders on this machine whose name the profile no longer has |
   | `workspace show`, `doctor/sync --workspace` | workspaces, described by their folder |
   | `which`, `run`, `account add` first argument, `use --agent` | `claude`, `codex` |
   | `run --account`, `workspace add --claude/--codex` | accounts of that agent |
   | `account add --plan/--auth`, `env --format`, `--color` | their fixed values |
   | `account add --secret` | `pass:`, `keychain:`, `op://`, `env:`, without a trailing space |
   | `workspace add --dir` | folders only |
   | `init --profile`, what follows `--` in `run` | files, as the shell does |
   | a name the user makes up | nothing, and no files |
   | `help` | the commands under what is typed |

   Answers read only the approved profile and squadrn's folders: no network, no secret
   resolved, no agent started, and an error answers nothing.
4. **`sqd doctor` adds an info line**, never a problem, when the startup file of a zsh or bash
   user does not load the completion: `tab completion is off; sqd init adds it to ~/.zshrc`.
5. **`sqd --help` groups its commands**: *Daily commands* (`doctor`, `run`, `usage`, `use`,
   `which`), *Setup commands* (`account`, `ide`, `init`, `profile`, `secret`, `sync`,
   `workspace`) and *Other commands* (`completion`, `env`, `self`, `version`). A command no
   group names falls into the last, so a new one still shows. Subcommands keep one
   `Commands:` list.
6. **A test walks the command tree**: an argument or a value flag without a completion fails
   it, so a new command cannot fall back to file names unnoticed.

## Considered and rejected

- An interactive menu when `sqd` runs with nothing: breaks scripts, needs a dependency, and
  Tab with descriptions answers the same need.
- Running `compinit` for the user: changes their shell, can print the "insecure directories"
  warning and slows its start.
- Writing the script to a cached file: one more file to keep in step with the binary, for no
  measurable gain; generating it takes under a millisecond.

## Consequences

- A new install gets Tab completion from `sqd init`; an existing one from running it again,
  which `sqd doctor` points to.
- zsh needs `compinit` before the line, as frameworks such as Oh My Zsh run; bash needs the
  bash-completion package. Without them the line is silent and `sqd doctor` still reports
  completion as on, since the line is there.
- `sqd --help` output changes; scripts read `--json`, not help.

## Status

Accepted.
