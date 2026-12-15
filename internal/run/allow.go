package run

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/ernilambar/hutch/internal/app"
)

// gitSubcommands are the only git subcommands that may run.
var gitSubcommands = map[string]bool{
	"--version":        true,
	"remote":           true,
	"fetch":            true,
	"rev-parse":        true,
	"cat-file":         true,
	"diff":             true,
	"show":             true,
	"ls-tree":          true,
	"merge-base":       true,
	"check-attr":       true,
	"check-ref-format": true,
	"grep":             true,
	"log":              true,
	"update-ref":       true,
}

// checkGit accepts only read-only git subcommands and flags.
func checkGit(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing subcommand")
	}
	if !gitSubcommands[args[0]] {
		return fmt.Errorf("subcommand %q is not allowed", args[0])
	}
	for _, arg := range args[1:] {
		if arg == "--ext-diff" || arg == "--textconv" {
			return fmt.Errorf("option %q is not allowed", arg)
		}
	}
	switch args[0] {
	case "--version":
		if len(args) > 1 {
			return fmt.Errorf("--version takes no arguments")
		}
		return nil
	case "remote":
		return checkGitRemote(args[1:])
	case "fetch":
		return checkGitFetch(args[1:])
	case "diff", "log", "show":
		return checkGitOutput(args[0], args[1:])
	case "grep":
		return checkGitGrep(args[1:])
	case "update-ref":
		return checkGitUpdateRef(args[1:])
	}
	return nil
}

func checkGitUpdateRef(args []string) error {
	if len(args) != 2 || args[0] != "-d" || !strings.HasPrefix(args[1], app.RefNamespace) {
		return fmt.Errorf("update-ref only allows -d under %s", app.RefNamespace)
	}
	return nil
}

func checkGitRemote(args []string) error {
	if len(args) != 1 || (args[0] != "-v" && args[0] != "--verbose") {
		return fmt.Errorf("remote only allows -v")
	}
	return nil
}

func checkGitFetch(args []string) error {
	allowedOptions := map[string]bool{
		"--no-write-fetch-head":   true,
		"--no-tags":               true,
		"--no-recurse-submodules": true,
		"--refmap=":               true,
	}
	remote := ""
	refspecs := 0
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			if !allowedOptions[arg] {
				return fmt.Errorf("fetch option %q is not allowed", arg)
			}
			continue
		}
		if remote == "" {
			remote = arg
			continue
		}
		spec := strings.TrimPrefix(arg, "+")
		_, destination, ok := strings.Cut(spec, ":")
		if !ok || destination == "" || !strings.HasPrefix(destination, app.RefNamespace) {
			return fmt.Errorf("fetch refspec %q must write under %s", arg, app.RefNamespace)
		}
		refspecs++
	}
	if remote == "" || refspecs == 0 {
		return fmt.Errorf("fetch needs a remote and a refspec under %s", app.RefNamespace)
	}
	return nil
}

func checkGitOutput(subcommand string, args []string) error {
	for _, arg := range args {
		if abbreviates(arg, "output") {
			return fmt.Errorf("%s option %q is not allowed", subcommand, arg)
		}
	}
	return nil
}

// abbreviates reports whether arg names the long option long, in full or as
// the unique prefix git accepts, with or without an attached value.
func abbreviates(arg, long string) bool {
	if !strings.HasPrefix(arg, "--") {
		return false
	}
	name, _, _ := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
	return name != "" && strings.HasPrefix(long, name)
}

func checkGitGrep(args []string) error {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			continue
		}
		if strings.HasPrefix(arg, "--") {
			if abbreviates(arg, "open-files-in-pager") {
				return fmt.Errorf("grep option %q is not allowed", arg)
			}
			continue
		}
		if strings.Contains(arg[1:], "O") {
			return fmt.Errorf("grep option %q is not allowed", arg)
		}
	}
	return nil
}

// checkGH accepts only read-only gh commands. The api command is restricted
// further by checkAPI.
func checkGH(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing subcommand")
	}
	if args[0] == "--version" {
		if len(args) > 1 {
			return fmt.Errorf("--version takes no arguments")
		}
		return nil
	}
	if len(args) < 2 {
		return fmt.Errorf("subcommand %q is not allowed", args[0])
	}
	switch args[0] {
	case "auth":
		if args[1] == "status" {
			return nil
		}
	case "pr":
		if args[1] == "view" || args[1] == "checks" {
			return nil
		}
	case "issue":
		if args[1] == "view" {
			return nil
		}
	case "api":
		return checkAPI(args[1:])
	}
	return fmt.Errorf("subcommand %q is not allowed", strings.Join(args[:2], " "))
}

// checkAPI allows GET requests and GraphQL queries whose query document has no
// mutation operation. Typed fields and file input are
// rejected because their content cannot be verified to be a static query.
func checkAPI(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("api needs an endpoint")
	}
	graphql := isGraphQL(args[0])
	for i := range args {
		arg := args[i]
		switch {
		case isShortCluster(arg):
			return fmt.Errorf("combined short flags %q are not allowed", arg)
		case arg == "-X" || arg == "--method":
			if i+1 >= len(args) {
				return fmt.Errorf("%s needs a value", arg)
			}
			if !isGET(args[i+1]) {
				return fmt.Errorf("method %q is not allowed", args[i+1])
			}
		case strings.HasPrefix(arg, "--method="):
			if method := strings.TrimPrefix(arg, "--method="); !isGET(method) {
				return fmt.Errorf("method %q is not allowed", method)
			}
		case strings.HasPrefix(arg, "-X") && len(arg) > 2:
			if method := strings.TrimPrefix(strings.TrimPrefix(arg, "-X"), "="); !isGET(method) {
				return fmt.Errorf("method %q is not allowed", method)
			}
		case arg == "-f" || arg == "--raw-field":
			if !graphql {
				return fmt.Errorf("%s is only allowed for an inline graphql query", arg)
			}
			if i+1 >= len(args) {
				return fmt.Errorf("%s needs a value", arg)
			}
		case strings.HasPrefix(arg, "--raw-field=") || (strings.HasPrefix(arg, "-f") && len(arg) > 2):
			if !graphql {
				return fmt.Errorf("raw fields are only allowed for an inline graphql query")
			}
		case arg == "-F" || arg == "--field" || strings.HasPrefix(arg, "--field=") ||
			(strings.HasPrefix(arg, "-F") && len(arg) > 2):
			return fmt.Errorf("%s is not allowed: its value cannot be verified as a static query", arg)
		case arg == "--input" || strings.HasPrefix(arg, "--input="):
			return fmt.Errorf("%s is not allowed: its content cannot be verified as a static query", arg)
		}
	}
	if graphql {
		for _, query := range graphqlQueries(args) {
			if hasMutationOperation(query) {
				return fmt.Errorf("graphql mutations are not allowed")
			}
		}
	}
	return nil
}

// graphqlQueries extracts the query documents passed as raw fields or in a
// graphql URL query string.
func graphqlQueries(args []string) []string {
	var queries []string
	add := func(field string) {
		if strings.HasPrefix(field, "query=") {
			queries = append(queries, strings.TrimPrefix(field, "query="))
		}
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-f" || arg == "--raw-field":
			if i+1 < len(args) {
				add(args[i+1])
				i++
			}
		case strings.HasPrefix(arg, "--raw-field="):
			add(strings.TrimPrefix(arg, "--raw-field="))
		case strings.HasPrefix(arg, "-f") && len(arg) > 2:
			value := strings.TrimPrefix(arg, "-f")
			add(strings.TrimPrefix(value, "="))
		}
	}
	if strings.HasPrefix(args[0], "graphql?") {
		raw := strings.TrimPrefix(args[0], "graphql?")
		if values, err := url.ParseQuery(raw); err == nil {
			queries = append(queries, values["query"]...)
		} else if index := strings.Index(raw, "query="); index >= 0 {
			queries = append(queries, raw[index+len("query="):])
		}
	}
	return queries
}

// hasMutationOperation reports whether any top-level operation in the
// document is a mutation. Comments and strings are skipped, and names inside
// braces, parentheses or brackets are ignored, so a later operation selected
// with operationName cannot hide a mutation.
func hasMutationOperation(query string) bool {
	query = strings.TrimPrefix(query, "\ufeff")
	depth := 0
	for i := 0; i < len(query); {
		c := query[i]
		switch {
		case c == '#':
			for i < len(query) && query[i] != '\n' {
				i++
			}
		case strings.HasPrefix(query[i:], `"""`):
			end := blockStringEnd(query, i+3)
			if end < 0 {
				return true
			}
			i = end + 3
		case c == '"':
			i++
			for i < len(query) && query[i] != '"' && query[i] != '\n' {
				if query[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case c == '{' || c == '(' || c == '[':
			depth++
			i++
		case c == '}' || c == ')' || c == ']':
			depth--
			i++
		case isGraphQLNameByte(c):
			start := i
			for i < len(query) && isGraphQLNameByte(query[i]) {
				i++
			}
			if depth <= 0 && query[start:i] == "mutation" {
				return true
			}
		default:
			i++
		}
	}
	return false
}

// blockStringEnd returns the index of the closing """ of a block string
// starting at from, skipping escaped \""" sequences, or -1 when unterminated.
func blockStringEnd(query string, from int) int {
	for i := from; i+3 <= len(query); i++ {
		if query[i] == '\\' && strings.HasPrefix(query[i+1:], `"""`) {
			i += 3
			continue
		}
		if strings.HasPrefix(query[i:], `"""`) {
			return i
		}
	}
	return -1
}

// isShortCluster reports whether arg combines several gh short flags, such as
// -if or -iXPOST. Only a single value-taking short flag with an attached value
// is accepted, because a cluster can hide a field or method flag.
func isShortCluster(arg string) bool {
	if len(arg) <= 2 || arg[0] != '-' || arg[1] == '-' {
		return false
	}
	return !strings.ContainsRune("fFXHpqt", rune(arg[1]))
}

func isGraphQLNameByte(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func isGET(method string) bool { return strings.EqualFold(method, "GET") }

func isGraphQL(endpoint string) bool {
	return endpoint == "graphql" || strings.HasPrefix(endpoint, "graphql?") || strings.HasPrefix(endpoint, "graphql/")
}
