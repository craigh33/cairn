package service

import (
	"regexp"
	"strings"
)

const (
	projectScope = `(?:for|in) this (?:repo|repository|project|codebase)`
	standing     = `(?:please +)?(?:always|never|prefer|i prefer|we prefer|from now on,?) +.+`
)

// SuggestedPreference recognises a single explicit repository-wide statement.
// A request to change a preference proposes new wording only. The user chooses
// which rule it replaces and confirms the recipients in a separate review.
func SuggestedPreference(prompt string) string {
	if len(prompt) > maxPreferenceBytes || strings.ContainsAny(prompt, "?!;") {
		return ""
	}
	// Allow a line break only between the request and the single rule.
	const separator = `(?: +| *\r?\n *)`
	const remember = `(?:please +)?remember(?: +that| +to)? +`
	const update = `(?:please +)?(?:update|change) +my +(?:project preference|preference +` + projectScope + `)(?::| +to)`
	const action = `(?:please +)?(?:include|list|report|show|record|mention) +.+`
	const when = `when(?:ever)? you (?:open|create|write|draft) (?:a (?:pr|pull request|merge request)|an mr)`
	const scoped = projectScope + `[,:]?` + separator
	const request = `(?:` + remember + scoped + `|` + scoped + remember + `|` + update + separator + `)`
	const instruction = `(?:` + standing + `|` + when + `, +` + action + `)`
	return matchRule(prompt, []string{
		scoped + `(` + instruction + `)`,
		request + `(` + instruction + `|` + action + `)`,
		`(?:` + remember + `)?(` + standing + `) +` + projectScope + `[.]?`,
		`(` + when + ` +` + projectScope + `, +` + action + `)`,
	})
}

// Memory discovery has its own narrower syntax. A note supplies project scope,
// but never acts as a request to update a rule.
func memoryRule(text string) string {
	if len(text) > maxPreferenceBytes || strings.ContainsAny(text, "?!;\n\r") {
		return ""
	}
	return matchRule(text, []string{
		projectScope + `[,:]? +(` + standing + `)`,
		`(` + standing + `) +` + projectScope + `[.]?`,
		`(` + standing + `)`,
	})
}

func matchRule(input string, forms []string) string {
	input = strings.Trim(input, " ")
	for _, form := range forms {
		match := regexp.MustCompile(`(?i)^` + form + `$`).FindStringSubmatch(input)
		if match == nil {
			continue
		}
		text := strings.TrimSpace(match[1])
		if safeSuggestion(text) {
			return text
		}
		break
	}
	return ""
}

func safeSuggestion(text string) bool {
	const numbered = `(?:pr|mr|pull request|merge request|issue|ticket)`
	const scope = `(?:session|conversation|chat|task|` + numbered + `)`
	const interaction = `(?:request|response|prompt|run)`
	const task = `(?:time|once|one|branch|change|release|week|month|commit|file|build|sprint|` + interaction + `|` + scope + `)`
	const temporary = `(?:this|next) ` + task + `|current ` + task + ` only|current ` + scope +
		`|(?:for|in|within|during|on|throughout) (?:the (?:rest|duration|remainder) of )?(?:the )?current ` + interaction +
		`|` + numbered + `(?: ?# ?| )[0-9]+` +
		`|for now|for the time being|just once|as a one[- ]off|one[- ]time (?:exception|request)` +
		`|today|tomorrow|temporarily|until|instead|except`
	const negative = `(?:do not|don['’]t|never)`
	const rule = `(?:(?:project|personal|standing) )?(?:preference|memory|rule|instruction)`
	const asRule = `as (?:(?:a|my) )?` + rule
	const verb = `(?:save|store|record|retain|persist|keep|remember|memori[sz]e)`
	const destination = `(?:to|in|into) (?:your )?memory`
	const target = `(?:this|that|these|it|any of|the above|my prompt|my ` + rule + `|` + destination + `|` + asRule + `)\b` +
		`|a ` + rule + `(?:$|[.,:]| (?:about|for|of|from|that|in|to|into)\b)` +
		`|anything(?:$|[.,:]| (?:about|from|here|` + destination + `|` + asRule + `)\b)`
	const optOut = negative + ` (?:remember\b|add (?:this|that|it) (?:` + destination + `|` + asRule + `)\b|` +
		verb + `(?: (?:or|and) ` + verb + `)?(?: (?:` + target + `)|[.]?$))`
	const mixed = `(?:and|but|yet|however,?) (?:always|` + negative + `)`
	const otherScope = `(?:another|other|all|every) (?:(?:my|our) )?(?:repos?|repositories|repository|projects?|codebases?)`
	filter := regexp.MustCompile(
		`(?i)\b(?:` + temporary + `|` + otherScope + `|` + mixed + `)\b|\b` + optOut + `|[.] +|https?://`,
	)
	// Normalise spacing only for matching, preserving the user's exact wording.
	normal := strings.Join(strings.Fields(text), " ")
	valid := newPreferenceValidator()
	return !filter.MatchString(normal) && valid(text) && (normal == text || valid(normal))
}
