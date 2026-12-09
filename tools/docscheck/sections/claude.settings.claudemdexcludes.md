### `claudeMdExcludes`
Skip specific `CLAUDE.md` files when Claude Code loads [memory](https://code.claude.com/docs/en/memory.md#exclude-specific-claude-md-files). In a large monorepo, use it to skip CLAUDE.md files from other teams that aren't relevant to your work; [Exclude irrelevant CLAUDE.md files](https://code.claude.com/docs/en/large-codebases.md#exclude-irrelevant-claude-md-files) in the large-codebases guide walks through that case. Patterns match against absolute file paths.
* **Scope**: [`Any file`](#scopes)
* **Type**: array of strings, each a glob pattern or absolute path
* **Default**: unset, so Claude Code loads every CLAUDE.md it finds
```json settings.json theme={null}
{
"claudeMdExcludes": ["**/vendor/**/CLAUDE.md"]
}
```
Exclusions apply only to user, project, and local memory files; managed policy CLAUDE.md files can't be excluded.
