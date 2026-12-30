package mavenlaunch

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/processkit/processrunner"
)

func TestWindowsJavaArgumentsIntegration(t *testing.T) {
	java := os.Getenv("SCAGO_MAVEN_LAUNCH_JAVA")
	if java == "" {
		t.Skip("explicit JDK integration is not configured")
	}
	directory := t.TempDir()
	source := filepath.Join(directory, "Args.java")
	content := `class Args { public static void main(String[] args) { for (String a : args) System.out.println(java.util.Base64.getEncoder().encodeToString(a.getBytes(java.nio.charset.StandardCharsets.UTF_8))); } }`
	if err := os.WriteFile(source, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(directory, "standard launcher.cmd")
	content = "@echo off\r\n\"" + java + "\" \"" + source + "\" %*\r\nexit /b %ERRORLEVEL%\r\n"
	if err := os.WriteFile(script, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	arguments := []string{`space value`, `literal%PATH%`, `literal!value`, `a"b`, `a"&echo SCAGO_INJECTION&"b`, `ends\`, `one\"two`, `a^b`, `a|b`, `a(b)`, `a<b>c`, ""}
	invocation, err := Invocation(processrunner.Invocation{Binary: script, Args: arguments, Directory: directory, HideWindow: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := (processrunner.ProcessRunner{}).Run(ctx, invocation, processrunner.RunOptions{})
	if err != nil || result.State != processrunner.StateSuccess {
		t.Fatalf("Java launcher failed: %v %s %s", err, result.State, result.Output)
	}
	var actual []string
	for _, line := range strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(result.Output), "\r\n", "\n"), "\n"), "\n") {
		decoded, decodeErr := base64.StdEncoding.DecodeString(line)
		if decodeErr != nil {
			t.Fatalf("unexpected JVM output: %s", result.Output)
		}
		actual = append(actual, string(decoded))
	}
	if !reflect.DeepEqual(actual, arguments) {
		t.Fatalf("Java arguments changed: %#v", actual)
	}
}
