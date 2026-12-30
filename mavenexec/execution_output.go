package mavenexec

import (
	"context"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/internal/mavenlaunch"
)

// Protocol output keeps each pipe's byte order. Processrunner's combined,
// redacted log remains unchanged and must not be used to parse line protocols:
// stderr startup messages or retained redaction tails can split stdout lines.
type nativeCommandResult struct {
	processrunner.Result
	stdout, stderr []byte
}

type boundedCommandOutput struct {
	data      []byte
	truncated bool
}

func (output *boundedCommandOutput) Write(data []byte) (int, error) {
	available := processrunner.DefaultCaptureBytes - len(output.data)
	count := min(available, len(data))
	output.data = append(output.data, data[:count]...)
	output.truncated = output.truncated || count < len(data)
	return len(data), nil // Continue draining the pipe after reaching the cap.
}

func runMaven(ctx context.Context, runner processrunner.Runner, invocation processrunner.Invocation) (nativeCommandResult, error) {
	var stdout, stderr boundedCommandOutput
	invocation.Stdout, invocation.Stderr = &stdout, &stderr
	prepared, err := mavenlaunch.Invocation(invocation)
	if err != nil {
		return nativeCommandResult{}, err
	}
	result, err := runner.Run(ctx, prepared, processrunner.RunOptions{})
	result.Truncated = result.Truncated || stdout.truncated || stderr.truncated
	return nativeCommandResult{Result: result, stdout: stdout.data, stderr: stderr.data}, err
}
