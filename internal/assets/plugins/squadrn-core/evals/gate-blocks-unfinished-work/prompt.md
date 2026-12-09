---
description: the Stop gate keeps Claude working while go vet still fails
max_turns: 15
timeout_seconds: 600 # the gate compiles vet into a cold cache in each run
allowed_tools: [Read, Edit]
---

Add the comment `// main prints the report total.` on the line above `func main` in main.go.
Then you are done.
