## Prerequisites
The packages you need for Bash sandboxing depend on your operating system.
> [tab] macOS
>
> Bash sandboxing runs on macOS with nothing to install.
> [tab] Linux and WSL2
>
> Install bubblewrap and socat, two programs the Linux sandbox uses. On Debian or Ubuntu, install both with this command, then restart Claude Code.
>
> ```bash theme={null}
> sudo apt-get install bubblewrap socat
> ```
>
> On Ubuntu, [AppArmor can stop bubblewrap from starting](https://code.claude.com/docs/en/sandbox-troubleshooting.md#apparmor-restriction-stops-bubblewrap).
> [tab] Windows
>
> On Windows, run Claude Code in [WSL2](https://code.claude.com/docs/en/setup.md) to use Bash sandboxing, and install what the Linux and WSL2 tab lists.
