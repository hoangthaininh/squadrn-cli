# 0042. CLI UX round three: consistent suggestions, readable doctor, neon brand color

## Context

A review of every `--help`, error and real output of `sqd`, benchmarked against Claude Code's
CLI reference and clig.dev, found that the foundations held: three-part errors with stable
codes, exit codes with meaning, a plan before every write, `--dry-run`, color that follows
`NO_COLOR`. What it lost on was consistency and the gaps between commands:

- A typo got a corrected `Run:` line for a command, a flag, an account or a shell, but not for
  an agent (`sqd run claud`) or a flag value (`--color nevr`, `--plan mx`, `--format fsh`):
  those sent the user to `--help` and dropped what they had typed.
- Cobra checks arguments before flags that cannot go together, so `sqd use --reset --continue`
  blamed a missing account instead of the pair of flags.
- `sqd --version` and `-v` were unknown flags, while `claude --version`/`-v` exist (Claude Code
  CLI reference, "CLI flags").
- `doctor` fixed its area column at seven characters, so `launcher` and `completion` pushed
  their message out of line; long messages and notes ran to 150 columns although the spec
  wraps at the terminal width, at most 100; the width was measured on stderr while doctor
  writes to stdout; group headings were plain although the color table makes them bold; the
  same `info usage` line repeated for every account.
- `sync` read agent versions and asked each agent about its sign-in, and `profile pull`
  fetched over the network, without a progress line; the spec already asks for one.
- An I/O failure always said "squadrn stopped there and recorded any changes it had already
  made", which alarms after a `--dry-run` that changes nothing.
- The brand color was the terminal's plain cyan; the owner asked for a neon brand color, set
  apart from Claude Code's orange.

## Decision

The work ships in three phases, one pull request each. This record covers all three; phase 1
lands with it.

### Phase 1: bugs and consistency

1. **Every value gets a suggestion.** An agent name and a value of a flag with fixed choices
   (`--color`, `--no-color`, `--format`, `--auth`, `--plan`) go through the nearest-name
   suggestion that commands, flags and accounts already use: `Did you mean "never"?` and the
   command line as typed with the value corrected. A value near none of them still lists the
   valid ones.
2. **Flags that cannot go together are reported first**, for every command, before its
   arguments are checked.
3. **`sqd --version` and `sqd -v`** print what `sqd version` prints. `-v` is free: ADR-0031
   dropped `--verbose`.
4. **doctor reads as a table.**
   - The area column is as wide as the longest area of the run (`sqd secret check` aligns its
     account names the same way).
   - On a terminal, a message wraps at its width with a hanging indent; a note wraps beside
     its code, or under it when fewer than 40 columns are left. On a pipe or in a file each
     line stays whole, for grep and CI logs (clig.dev, "Output").
   - A `Run:` command never wraps, so it can be copied whole.
   - Group headings are bold.
   - The accounts with their own statusLine share one `info usage` line.
   The human output is not a contract: scripts read `--json`, which does not change.
5. **Progress lines** while `sync` reads agent versions and asks about sign-ins after it
   applies, and while `profile pull` fetches. They follow the existing rule: stderr, a
   terminal only, never in `--quiet` or `--json`.
6. **An I/O failure before the run wrote anything says `squadrn stopped there; nothing was
   changed.`** The count of writes the run made decides, so it holds for a dry run and for a
   failure before the first write alike.
7. **The brand color is neon cyan, `#00F0FF`**, in the finest form the terminal says it can
   show: 24-bit (`38;2;0;240;255`) when `COLORTERM` is `truecolor` or `24bit`, the 256-color
   `38;5;51` when `TERM` names 256 colors, else the bright cyan of the 16-color palette
   (SGR 96). The `info` label turns blue, so it never reads as the brand. Status colors stay
   the 8 basic ones, which follow the user's palette on dark and light backgrounds.

### Phase 2: errors, help and the first run

- A bare `sqd init` already asks for the profile's Git URL with a terminal, an empty answer
  starting from the template; without a terminal it stays a usage error. The hint of
  `profile.not_found`, which sent every new user to `sqd init --template` even when they join
  a team, names `sqd init` and says what it offers; the first example of `sqd --help` and
  `sqd init --help` is `sqd init`.
- A missing account or workspace name shows the usage line in place of the reason and runs
  the command that lists the names (`sqd account list`, `sqd workspace list`), as clap prints
  `Usage:`; `--help` stays the fallback where no list fits (a new name, `account purge`).
- `--help` adds `Arguments:`, one line per argument of the usage line, held by a test that
  walks the tree; splits the command's own `Flags:` from `Global flags:` (`--color`,
  `--no-color`, `-h`), as gh shows inherited flags apart; and links the docs of the
  release's tag, or `main` for a build that is not a release.
- `which` counts the variables it clears in one line (`unset 14 variables that could pick
  another account; sqd env lists them`); `sqd env` and `--json` still name each one. Outside
  every workspace it prints its sentence and the binary, without rows of `-`.
- The account in use reads `cmp-main (in use)` in `workspace list`, the words `sqd use`
  uses, instead of an unexplained `*`.

### Phase 3: a flag contract, held by a test

- **The contract.** Every command with a result has `--json`; every command that asks before
  it writes (it has `--yes`) also has `--dry-run` and `-q`; a check that exits 3 (`doctor`,
  `secret check`) has `-q`. `TestFlags_Contract` walks the tree and fails on a command that
  breaks it, as the completion test of ADR-0041 does.
- **Left without `--json`, on purpose:** `completion` prints a script for the shell; `run`,
  `account login` and `account logout` hand the terminal to the agent, whose output squadrn
  does not read; `help` prints help.
- **Added:**
  - `--json` to `account add` and `workspace add` (one shape: the table, whether it was
    appended and committed, the next steps), `account purge`, `ide vscode install` and
    `uninstall`, `self uninstall` and `init` (the shape of `sync`), and `profile pull`.
  - `--dry-run` to `init`, which works out its plan before writing anything: the folders,
    the profile (cloned or from the template), the shims and the startup file it offers to
    edit; and to `profile pull`, which fetches (that moves only the remote-tracking refs),
    shows the commits, and approves nothing.
  - `-q` to `secret check` and `self uninstall`.
- With `--json`, a command that would ask needs `--yes`, as `sync` already does.

## Rejected

- **A fixed area width**, set to the longest area doctor can print
  (`instructions`): every common line would carry five columns of padding for a line most
  runs never show.
- **A menu on bare `sqd`**: it breaks scripts and adds a dependency; Tab with descriptions
  (ADR-0041) covers discovery.
- **`--verbose`**, dropped by ADR-0031; `-v` follows Claude Code and prints the version.
- **JSON by default**, as `claude auth status` does: sqd's readers are people first.
- **`doctor --fix`**: `claude doctor` is read-only as well; fixes go through `Next:`.
- **Renaming `use` or `which`**: the churn costs more than the names do.
- **Emoji, Unicode spinners, 256-color status colors, a background color**: they break the
  ASCII rule, CI logs and light themes.
- **Neon green or magenta as the brand**: green reads as success; magenta was set aside for
  the sky theme the spec keeps.

## Consequences

- Testscripts match doctor lines with flexible spacing (`^  ok +git +found`), since the
  column follows the run.
- The spec's color table, message table and ADR table change; `docs/reference` gains
  `--version`.
- Terminals that report neither truecolor nor 256 colors show bright cyan, which their theme
  may render close to the old cyan.
