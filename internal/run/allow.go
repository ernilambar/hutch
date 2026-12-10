package run

import (
	"fmt"
	"strings"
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
}

// checkGit accepts only read-only git subcommands.
func checkGit(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing subcommand")
	}
	if !gitSubcommands[args[0]] {
		return fmt.Errorf("subcommand %q is not allowed", args[0])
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

// checkAPI allows GET requests and GraphQL queries with an inline query that
// contains no mutation. Typed fields and file input are rejected because their
// content cannot be verified to be a static query.
func checkAPI(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("api needs an endpoint")
	}
	graphql := isGraphQL(args[0])
	for i := range args {
		arg := args[i]
		switch {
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
		case arg == "-F" || arg == "--field":
			return fmt.Errorf("%s is not allowed: its value cannot be verified as a static query", arg)
		case arg == "--input" || strings.HasPrefix(arg, "--input="):
			return fmt.Errorf("%s is not allowed: its content cannot be verified as a static query", arg)
		}
	}
	if graphql && strings.Contains(strings.ToLower(strings.Join(args, " ")), "mutation") {
		return fmt.Errorf("graphql mutations are not allowed")
	}
	return nil
}

func isGET(method string) bool { return strings.EqualFold(method, "GET") }

func isGraphQL(endpoint string) bool {
	return endpoint == "graphql" || strings.HasPrefix(endpoint, "graphql?") || strings.HasPrefix(endpoint, "graphql/")
}
