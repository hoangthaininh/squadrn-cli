---
type: regex
pattern: '^(feat|fix|docs|refactor|perf|test|build|ci|chore)(\([a-z0-9._/-]+\))?!?: [^\s].{0,70}$'
flags: m
target: last_message
---
