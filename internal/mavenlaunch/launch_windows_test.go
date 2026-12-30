package mavenlaunch

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/processkit/processrunner"
	"golang.org/x/sys/windows"
)

func TestWindowsArgumentHelper(t *testing.T) {
	output := os.Getenv("SCAGO_ARGUMENT_OUTPUT")
	if output == "" {
		return
	}
	for index, argument := range os.Args {
		if argument != "--" {
			continue
		}
		data, err := json.Marshal(os.Args[index+1:])
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(output, data, 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("argument boundary missing")
}

func TestWindowsStandardBatchArguments(t *testing.T) {
	directory := t.TempDir()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(directory, "maven % launcher !.cmd")
	content := "@echo off\r\n\"" + binary + "\" -test.run=^TestWindowsArgumentHelper$ -- %*\r\nexit /b %ERRORLEVEL%\r\n"
	if err = os.WriteFile(script, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	// Embedded quotes use Java's parser, which differs from Go's parser. Their
	// real-JVM coverage lives in the opt-in Java integration test.
	arguments := []string{"alpha beta", "-Dx=a&b", "-Dx=100%PATH%", "-Dx=one!two", `ends\`, `a^b`, `a|b`, `a(b)`, `a<b>c`, ""}
	output := filepath.Join(directory, "arguments.json")
	invocation, err := Invocation(processrunner.Invocation{Binary: script, Args: arguments, Directory: directory, Environment: map[string]string{"SCAGO_ARGUMENT_OUTPUT": output}, HideWindow: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	result, err := (processrunner.ProcessRunner{}).Run(ctx, invocation, processrunner.RunOptions{})
	if err != nil || result.State != processrunner.StateSuccess || strings.Contains(string(result.Output), "SCAGO_INJECTION") {
		t.Fatalf("batch launch failed: %v %s %s", err, result.State, result.Output)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var actual []string
	if err = json.Unmarshal(data, &actual); err != nil || !reflect.DeepEqual(actual, arguments) {
		t.Fatalf("arguments changed: %v %#v", err, actual)
	}
}

func TestWindowsUnrepresentableArguments(t *testing.T) {
	for _, value := range []string{"a\nb", "a\rb", "a\x00b", strings.Repeat("x", commandLimit)} {
		if _, err := Invocation(processrunner.Invocation{Binary: "mvn.cmd", Args: []string{value}}); err == nil {
			t.Fatal("unrepresentable command accepted")
		}
	}
}

func TestWindowsWaitingHelper(t *testing.T) {
	filename := os.Getenv("SCAGO_WAITING_PID")
	if filename == "" {
		return
	}
	if err := os.WriteFile(filename, []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Minute)
}

func TestWindowsBatchTimeoutCleansChild(t *testing.T) {
	directory := t.TempDir()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(directory, "waiting launcher.cmd")
	content := "@echo off\r\n\"" + binary + "\" -test.run=^TestWindowsWaitingHelper$\r\nexit /b %ERRORLEVEL%\r\n"
	if err = os.WriteFile(script, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(directory, "child.pid")
	invocation, err := Invocation(processrunner.Invocation{Binary: script, Directory: directory, Environment: map[string]string{"SCAGO_WAITING_PID": filename}, HideWindow: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, runErr := (processrunner.ProcessRunner{}).Run(ctx, invocation, processrunner.RunOptions{})
	if runErr != nil || result.State != processrunner.StateTimedOut {
		t.Fatalf("batch did not time out: %s %v", result.State, runErr)
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal("child was not started: ", err)
	}
	pid, err := strconv.ParseUint(string(data), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err == windows.ERROR_INVALID_PARAMETER {
		return // The process has already been reaped.
	}
	if err != nil {
		t.Fatal(err)
	}
	// TerminateJobObject is asynchronous: a job with no active processes can
	// still have a process handle awaiting its final kernel exit signal.
	started := time.Now()
	state, waitErr := windows.WaitForSingleObject(process, 3000)
	t.Logf("child exit confirmation after runner cleanup: %s", time.Since(started))
	closeErr := windows.CloseHandle(process)
	if waitErr != nil || closeErr != nil || state != windows.WAIT_OBJECT_0 {
		t.Fatalf("batch child survived processkit cleanup: state=%d wait=%v close=%v", state, waitErr, closeErr)
	}
}
