// Purpose: Parse local commands without involving a model or shell.
// Pattern: Pure Function.
// Usage: Imported by terminal input handling; tested with go test ./internal/commands.
// Related: internal/commands/parse_test.go, internal/commands/catalog.go, internal/tui, docs/development.md.

package commands

import (
	"strings"
	"unicode"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Kind uint8

const (
	Empty Kind = iota
	Message
	Model
	Directory
	Quit
	Exit
	NewSession
	Language
	Mode
	Config
	Skills
	Compact
	MCP
	Usage
)

const MaxInputBytes = 16 * 1024 * 1024
const compactCommand = "!compact"

func IsCompaction(text string) bool { return strings.TrimSpace(text) == compactCommand }

type Command struct {
	Kind     Kind
	Argument string
}

func Parse(input string) (Command, error) {
	if len(input) > MaxInputBytes || !utf8.ValidString(input) || strings.ContainsRune(input, 0) {
		return Command{}, faults.Errorf(diagcatalog.CommandsInvalidOrOversizedInput)
	}
	input = strings.TrimSpace(input)
	if input == "" {
		return Command{Kind: Empty}, nil
	}
	if input == ":q" {
		return Command{Kind: Quit}, nil
	}
	if !strings.HasPrefix(input, "!") {
		return Command{Kind: Message, Argument: input}, nil
	}
	words, err := quotedWords(input)
	if err != nil {
		return Command{}, err
	}
	var kind Kind
	for _, command := range catalog {
		if words[0] == command.name {
			kind = command.kind
			break
		}
	}
	if kind == Empty {
		return Command{}, faults.Errorf(diagcatalog.CommandsUnknownCommand, words[0])
	}
	if len(words) > 1 && kind != Directory || len(words) > 2 {
		return Command{}, faults.Errorf(diagcatalog.CommandsInvalidArgumentsFor, words[0])
	}
	command := Command{Kind: kind}
	if len(words) == 2 {
		command.Argument = words[1]
	}
	return command, nil
}

// Quoting only groups literal paths; it never expands variables or executes text.
func quotedWords(input string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote rune
	escaped, started := false, false
	for _, char := range input {
		if escaped {
			word.WriteRune(char)
			escaped, started = false, true
			continue
		}
		if char == '\\' && quote != '\'' {
			escaped, started = true, true
			continue
		}
		if quote != 0 {
			if char == quote {
				quote = 0
			} else {
				word.WriteRune(char)
			}
			continue
		}
		if char == '\'' || char == '"' {
			quote, started = char, true
			continue
		}
		if unicode.IsSpace(char) {
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
			continue
		}
		word.WriteRune(char)
		started = true
	}
	if quote != 0 || escaped {
		return nil, faults.Errorf(diagcatalog.CommandsUnterminatedQuoteOrEscape)
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}
