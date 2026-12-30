// Package cli handles Cairn's command line and terminal output.
package cli

import (
	"fmt"
	"io"
)

const usage = `Cairn — portable memory for coding agents

Run cairn in a terminal to open the interactive app and choose providers on first use.
Homebrew users can skip cairn install. It only copies a manual download.

Usage: cairn [--help | --version]
       cairn install [--dir PATH] [--replace]
       cairn settings list|get KEY|set KEY VALUE|reset KEY [--json] [--root PATH]
       cairn completion bash|zsh|fish|powershell
       cairn detect [--personal | --repo PATH --project NAME] [--root PATH] [--json]
       cairn vault connect FOLDER [--note RELATIVE.md | --publish-only] [--here | --project NAME] [--agents] [--apply]
       cairn vault publish ID [--apply]
       cairn vault review [ID]
       cairn vault review ID (--keep local|vault|both|unselect|defer | --moved-to RELATIVE.md) [--approve CODE]
       cairn vault status | disconnect [--apply]
       cairn sync [--json] | sync --to PROVIDERS|local|none [--apply]
       cairn filters PROVIDER [--json]
       cairn filters PROVIDER (--project NAME | --source NAME | --entry ID | --clear) [--apply]
       cairn filters PROVIDER (--only-project NAME | --only-source NAME | --only-entry ID) [--apply]
       cairn filters PROVIDER (--skill BINDING/MODULE/ID | --only-skill BINDING/MODULE/ID | --clear-skills) [--apply]
       cairn filters PROVIDER (--pause | --resume) [--apply]
       cairn source add REPOSITORY [--module IDS] [--to PROVIDERS] [--skills] [--review-revisions] [--approve CODE]
       cairn source review ALIAS/MODULE [--fetch CODE] [--folder PATH] [--review-revisions] [--approve CODE]
       cairn source init|check DIRECTORY
       cairn module list | enable|disable|pause|resume|rollback|remove KEY [--approve CODE]
       cairn module share KEY --to PROVIDERS|none [--approve CODE]
       cairn module disable-skills KEY [--approve CODE]
       cairn module review-revisions|auto-update KEY [--approve CODE]
       cairn module correct KEY --text TEXT [--approve CODE]
       cairn module copy|keep|accept|exclude|include KEY [--approve CODE]
       cairn team list [--from FOLDER] | offer KEY... --output FOLDER
       cairn team accept KEY --from FOLDER [--to PROVIDER] [--approve CODE]
       cairn team keep KEY --from FOLDER [--approve CODE]
       cairn team remove FILE --to PROVIDER [--approve CODE]
       cairn thread import [--source AGENT --stream NAME | --file EXPORT] [--turns RANGE] [--redact SPAN] [--approve CODE]
       cairn thread list | search | show ID [--turns RANGE] [--json]
       cairn thread rename|delete ID [--approve CODE]
       cairn thread open|resolve|redact|promote ID --turns RANGE [--approve CODE]
       cairn thread export ID --output FILE [--turns RANGE] [--approve CODE]
       cairn thread resume ID --to AGENT --anchor N --turns RANGE [--mode quotes|recap|both] [--approve CODE]
       cairn thread reply ID --from AGENT --anchor N --retry NAME [--pair] [--approve CODE]
       cairn memory history ID [--diff A,B | --restore VERSION | --clear] [--approve CODE] [--json]
       cairn skill status PROVIDER
       cairn skill enable PROVIDER [--write] [--apply]
       cairn skill disable PROVIDER [--apply]
       cairn skill remove PROVIDER [--apply]
       cairn skill recall PROVIDER QUERY [--project NAME]
       cairn skill remember PROVIDER TEXT [--project NAME]
       cairn skill refresh PROVIDER
       cairn schedule status|enable|pause|resume|run|disable
       cairn config export DESTINATION
       cairn repo set|push|restore
       cairn repo sync enable REMOTE [--base main] [--branch cairn] [--path .cairn] [--approve CODE]
       cairn repo sync status|run|pause|disconnect
       cairn repo sync review [--diff KEY | --local KEY | --remote KEY] [--approve CODE]
       cairn project status|bind [PROJECT]|separate|skip|undo [--approve CODE] [--json]
       cairn conflicts [--report] [--file FILE [--from PROVIDER] [--project NAME]] [--json]
       cairn conflicts KEY [--file FILE [--from PROVIDER] [--project NAME]]
       cairn conflicts KEY --keep mine|incoming|defer [--approve CODE]
       cairn conflicts KEY --merge FILE [--approve CODE]
       cairn setup AGENT:LEVEL... [--project NAME] [--apply] (memory, startup or capture)
       cairn switch claude|codex|antigravity [--project NAME] [--with-memory] [--on-start | --capture] [--apply]
       cairn preferences portable
       cairn preferences export ID REVISION | restore KEY | revoke KEY [--approve CODE]
       cairn preferences defaults list|add|use|off|edit|remove [--approve CODE]
       cairn preferences list
       cairn preferences approve ID REVISION AGENTS (comma-separated)
       cairn preferences replace APPROVED_ID REVISION SUGGESTION_ID
       cairn preferences edit ID REVISION TEXT | remove ID REVISION
       cairn agent status [--json]
       cairn agent compare FROM TO [--json]
       cairn agent repair PROVIDER [--approve CODE]
       cairn agent search QUERY | remember TEXT | correct ID REVISION TEXT | disconnect
       cairn agent handoff | wrap-up REVIEW TEXT | clear-handoff REVIEW
       cairn handoff reminders PROVIDER on|off [--approve CODE]
       cairn agent session-start claude|codex|antigravity
       cairn agent capture claude|codex|antigravity
       cairn init [--root PATH] [--json]
       cairn memory add [--project NAME] TEXT
       cairn memory list [--project NAME]
       cairn memory health [--json]
       cairn memory search [--project NAME] QUERY
       cairn memory show ID
       cairn memory expiry ID (--at RFC3339 | --release TAG | --branch NAME --target NAME | --reactivate) [--approve CODE] [--json]
       cairn memory archive [--json]
       cairn memory update --revision N ID TEXT
       cairn memory delete --revision N ID
       cairn memory retire ID [--revision N] [--clear-history] [--approve CODE] [--json]
       cairn memory backup [--project NAME [--directory PATH]] NEW_DIRECTORY
       cairn memory restore DIRECTORY
       cairn memory pull [--root PATH] ID
       cairn memory push [--root PATH] [--dry-run] ID
       cairn scan (--from claude|codex|kiro|cursor|antigravity | --file NOTE.md) [--repo PATH --project NAME] [--directory PATH]
       cairn scan --from kiro [--agent NAME] [--client cli-3.7.1+] [--repo PATH --project NAME]
       cairn scan --from claude --memory-dir PATH --project NAME
       cairn scan --from claude --memory --repo PATH --project NAME
       cairn import --private --from PROVIDER --file NOTE.md [--project NAME] [--report | --dry-run] [--json]
       cairn import --private --from claude --memory-dir PATH --project NAME [--report | --dry-run] [--json] ID...
       cairn import [scan options] [--root PATH] [--report | --dry-run] [--keep-duplicates] ID...

       cairn inventory [--root PATH] [--json]
       cairn diff|apply --to PROVIDER [--client CLIENT] [--agent NAME] --output STAGING [--project NAME] ID...

In filters, --project garden excludes garden. Use --only-project garden to include only garden.
Run cairn filters --help or cairn skill ACTION --help for all options.
For memory add, search, show, update, delete, backup, restore, pull and push,
put --json, --driver and --database before the text, ID or path.
For import, diff and apply, put --json before any IDs.

  -h, --help     Show this help
  -v, --version  Print the build version
`

// Run executes a command and returns its process exit code.
func Run(args []string, version string, stdout, stderr io.Writer) int {
	var err error
	switch {
	case len(args) == 0 || (len(args) == 1 && (args[0] == "-h" || args[0] == "--help")):
		_, err = fmt.Fprint(stdout, usage)
	case len(args) == 1 && (args[0] == "-v" || args[0] == "--version"):
		_, err = fmt.Fprintln(stdout, "cairn", version)
	default:
		_, _ = fmt.Fprintln(stderr, "Invalid arguments. Run cairn --help for usage.")
		return 2
	}

	if err != nil {
		return 1
	}

	return 0
}
