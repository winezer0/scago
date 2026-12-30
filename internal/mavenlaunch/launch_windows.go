package mavenlaunch

import (
	"fmt"
	"maps"
	"strings"
	"unicode/utf16"

	"github.com/winezer0/processkit/processrunner"
	"golang.org/x/sys/windows"
)

const (
	commandVariable    = "SCAGO_MAVEN_LAUNCH_COMMAND"
	commandReference   = "%" + commandVariable + "%"
	commandLimit       = 8191
	invalidArguments   = "Maven arguments cannot be represented by the Windows command launcher"
	commandInterpreter = "cmd.exe"
)

// Invocation runs the standard batch launcher under cmd, within processkit's
// process tree. An environment expansion avoids Go's C-runtime quoting of the
// complete /c command. Expansion is single-pass and delayed expansion is off:
// percent and exclamation characters in arguments remain literal.
func Invocation(invocation processrunner.Invocation) (processrunner.Invocation, error) {
	arguments := append([]string{invocation.Binary}, invocation.Args...)
	for i, argument := range arguments {
		if strings.ContainsAny(argument, "\x00\r\n") {
			return invocation, fmt.Errorf(invalidArguments)
		}
		arguments[i] = quoteArgument(argument)
	}
	command := strings.Join(arguments, " ")
	if len(utf16.Encode([]rune(command))) >= commandLimit {
		return invocation, fmt.Errorf(invalidArguments)
	}
	directory, err := windows.GetSystemDirectory()
	if err != nil {
		return invocation, fmt.Errorf(invalidArguments)
	}
	invocation.Binary = directory + `\` + commandInterpreter
	invocation.Args = []string{"/d", "/s", "/v:off", "/c", commandReference}
	invocation.Environment = maps.Clone(invocation.Environment)
	if invocation.Environment == nil {
		invocation.Environment = map[string]string{}
	}
	invocation.Environment[commandVariable] = command
	return invocation, nil
}

// Doubled quotes keep cmd's metacharacters quoted and are understood by Java's
// Windows argument parser. Backslashes before quotes and the closing delimiter
// must be doubled to survive the Java argument parsing pass.
func quoteArgument(argument string) string {
	var output strings.Builder
	output.WriteByte('"')
	slashes := 0
	for _, character := range argument {
		if character == '\\' {
			slashes++
			continue
		}
		if character == '"' {
			output.WriteString(strings.Repeat(`\`, slashes*2) + `""`)
		} else {
			output.WriteString(strings.Repeat(`\`, slashes))
			output.WriteRune(character)
		}
		slashes = 0
	}
	output.WriteString(strings.Repeat(`\`, slashes*2))
	output.WriteByte('"')
	return output.String()
}
