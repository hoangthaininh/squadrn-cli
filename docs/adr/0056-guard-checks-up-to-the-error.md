# 0056. guard-bash checks everything before a syntax error, and hidden files of home

## Context

- ADR 0036 decision 3 has guard-bash check the statements before a syntax error, because a
  shell runs them, and resume past the error. "Statement" meant what the parser returns: a
  whole `&&` list, pipeline or compound command. An error at the end of one dropped all of it,
  so `rm -rf ~ && echo $(( 1 + ))`, `{ rm -rf ~; echo $((1+)); }` and
  `sqd internal secret-resolve ci | cat && echo $((1+))` passed, although bash finds the
  arithmetic error only when it expands `echo`'s argument, after the first command ran. The
  command is chosen by the model and so untrusted (spec, "Đầu vào đối kháng").
- `rm -rf ~/*` was blocked but `rm -rf ~/.*` was not, though it deletes `~/.ssh` and the
  agents' folders. Neither was `~/*/`, which the spec's rule already covered.

## Decision

1. **Everything before the error is checked.** When neither dialect parses the source, it is cut
   at the error and parsed again with the closing tokens it lacks filled in
   (`syntax.RecoverErrors`), so the start of the broken statement is checked too, inside
   blocks, subshells and command substitutions. When that cut does not parse either, up to
   seven earlier separators (`;`, `&`, `|`, newline) are tried. Checking still resumes past the
   error as in ADR 0036.
2. **`rm` with a recursive flag blocks `/.*`, `~/.*` and `$HOME/.*`**, and any of the blocked
   targets with a trailing `/`, such as `~/*/`, with the reason the rule already had.

## Consequences

- A command with a syntax error now blocks when a part before the error breaks a rule. A cut
  can end inside a word: `rm -rf ~/` in front of an expansion that is itself invalid blocks,
  which errs toward the safe side, in a command that would have failed anyway.
- Valid commands parse once, as before; `BenchmarkGuardBash` is unchanged.
- guard-bash stays a safety net against mistakes, not a security boundary (ADR 0022).
- Observable: commands that passed are now blocked; no new string, code or flag. Tests:
  `TestGuardBash_Rules`.

## Rejected

- **Blocking every command that does not parse.** ADR 0036 rejected it: it would block ordinary
  zsh.
- **Splitting the text before the error at separators and checking each piece.** A piece such as
  `{ rm -rf ~` or `then rm -rf ~` does not parse alone, and separators inside quotes split words.
- **Blocking a bare `.*`,** as a bare `*` is. It is a separate rule for the current folder, and
  nobody has asked for it.

## Status

Accepted. Extends ADR 0036, decision 3.
