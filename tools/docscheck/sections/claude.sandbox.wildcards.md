##### Where wildcards work in sandbox paths
The wildcards `*`, `?`, and `**` work in the following path lists on macOS and in fewer places on Linux and WSL2:
| `sandbox.filesystem` list | What works on Linux and WSL2 | Example that doesn't work on Linux and WSL2 | What to write instead |
| :- | :- | :- | :- |
| `denyRead`, `allowRead`, and [`ask`](#sandbox-filesystem-ask) for reads | A trailing `/**` works, so `~/build/**` covers the same directory as `~/build`. Any other wildcard works only after the first directory name of the entry's [full path](#sandbox-path-prefixes). | `/**/*.pem` in `denyRead` covers nothing, so it blocks no reads | `/srv/**/*.pem`, with one entry for each top-level directory |
| `allowWrite`, `denyWrite`, and `ask` for writes | Only a trailing `/**` works, so `~/build/**` covers the same directory as `~/build` | `./src/*` covers only a file or directory in `src` that is itself named `*`, and nothing when there is none | `./src`, which covers everything under `src`, or one entry for each path |
In `~/keys/*.pem`, the wildcard comes after the first directory name, which is `home` for a home directory of `/home/alice`:
```text theme={null}
~/keys/*.pem the entry
/home/alice/keys/*.pem its full path
^^^^ the first directory name, home
```
On Linux and WSL2, the **Config** tab of `/sandbox` in a session warns about `Edit` permission rules that contain a wildcard other than a trailing `/**`. Those wildcards don't work for sandboxed commands. Add each path the rule should cover, or the directory that holds them, to `allowWrite` for an allow rule or `denyWrite` for a deny rule.
