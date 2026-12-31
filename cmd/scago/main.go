// Command scago resolves Maven dependencies using the shared library.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenanalysis"
	"github.com/winezer0/scago/sbom"
)

const (
	exitComplete            = 0
	exitPartial             = 1
	exitFailure             = 2
	exitEmpty               = 3
	maxInputBytes           = 64 << 20
	workspaceFailureMessage = "Maven analysis failed; see inventory diagnostics"
	cycloneDXAuditMessage   = "CycloneDX contains dependency facts and an audit summary; conditions and coverage details require " + inventory.FormatResultJSON + ". Conditional candidates do not prove simultaneous deployment."
)

type source struct {
	path string
	root *os.Root
}

// rootedSource uses Go's traversal-resistant root for module and parent reads.
type rootedSource struct{ root *os.Root }

func (s rootedSource) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, fs.ErrInvalid
	}
	return s.root.Open(filepath.FromSlash(name))
}

func execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scago", flag.ContinueOnError)
	flags.SetOutput(stderr)
	input := flags.String("path", "", "project directory (discovers Maven entries) or one POM file; resolves dependencies without builds")
	output := flags.String("out", "", "new output file; empty writes stdout; existing files are never overwritten")
	format := flags.String("format", inventory.FormatJSON, inventory.FormatJSON+", "+inventory.FormatResultJSON+", "+mavenanalysis.FormatJSON+" or "+sbom.FormatCycloneDXJSON)
	limit := flags.Int("max-bytes", maven.DefaultMaxBytes, "maximum POM bytes (at most 64 MiB)")
	var scope inventory.Scope
	flags.BoolVar(&scope.ExcludeTools, "exclude-tools", false, "exclude explicitly classified build-tool occurrences")
	flags.BoolVar(&scope.ExcludeDev, "exclude-dev", false, "report dependency scope excluding development-only paths")
	flags.BoolVar(&scope.DirectOnly, "direct-only", false, "report only direct dependency occurrences")
	remote := bindRemoteFlags(flags)
	command := bindCommandFlags(flags)
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitComplete
		}
		return exitFailure
	}
	if *input == "" || flags.NArg() != 0 || *limit <= 0 || *limit > maxInputBytes || (*format != inventory.FormatJSON && *format != inventory.FormatResultJSON && *format != mavenanalysis.FormatJSON && *format != sbom.FormatCycloneDXJSON) {
		fmt.Fprintln(stderr, "invalid path, arguments, byte limit or output format")
		return exitFailure
	}
	ctx, cancel := context.WithTimeout(ctx, remote.timeout)
	defer cancel()
	options, cleanup, err := remote.options(ctx, command.home)
	if err != nil {
		fmt.Fprintln(stderr, "invalid Maven configuration:", err)
		return exitFailure
	}
	defer func() {
		if err := cleanup(); err != nil {
			fmt.Fprintln(stderr, "close Maven configuration:", err)
		}
	}()
	inputSource, err := readSource(ctx, *input, *limit)
	if err != nil {
		fmt.Fprintln(stderr, "read POM:", err)
		return exitFailure
	}
	defer inputSource.root.Close()
	options.Options = maven.Options{MaxBytes: *limit, Path: inputSource.path}
	options.Workspace = inputSource.path == "."
	var sources fs.FS = rootedSource{inputSource.root}
	if command.useSourceDirectory {
		if inputSource.path != "." {
			fmt.Fprintln(stderr, "borrowed source execution requires a directory -path")
			return exitFailure
		}
		command.directory, sources = inputSource.root.Name(), nil
	}
	report, err := command.analyze(ctx, sources, options)
	result := report.Result
	if err != nil {
		fmt.Fprintln(stderr, "scan POM:", err)
		return exitFailure
	}
	if scope.ExcludeDev || scope.DirectOnly || scope.ExcludeTools {
		result, err = result.ForScope(scope)
		if err != nil {
			fmt.Fprintln(stderr, "project dependency scope:", err)
			return exitFailure
		}
	}
	var encoded []byte
	if *format == mavenanalysis.FormatJSON {
		report.Result = result
		encoded, err = json.Marshal(report)
	} else if *format == inventory.FormatResultJSON {
		encoded, err = json.Marshal(result)
	} else if *format == sbom.FormatCycloneDXJSON {
		encoded, err = sbom.MarshalCycloneDXResult(result)
	} else {
		encoded, err = inventory.Marshal(result.Document)
	}
	if err != nil {
		fmt.Fprintln(stderr, "encode result:", err)
		return exitFailure
	}
	if err := ctx.Err(); err != nil {
		fmt.Fprintln(stderr, "scan canceled:", err)
		return exitFailure
	}
	if err := writeOutput(*output, append(encoded, '\n'), stdout); err != nil {
		fmt.Fprintln(stderr, "write result:", err)
		return exitFailure
	}
	if *format == sbom.FormatCycloneDXJSON {
		fmt.Fprintln(stderr, cycloneDXAuditMessage)
	}
	if result.Status == inventory.StatusFailed {
		fmt.Fprintln(stderr, workspaceFailureMessage)
		return exitFailure
	}
	if result.Status == inventory.StatusPartial {
		fmt.Fprintln(stderr, "partial coverage: some Maven models or dependencies remain unresolved; see inventory diagnostics")
		if !hasDependencies(result.Document) && (!options.Workspace || len(result.Document.Nodes) == 0) {
			return exitFailure
		}
		return exitPartial
	}
	if !hasDependencies(result.Document) {
		return exitEmpty
	}
	return exitComplete
}

func hasDependencies(document inventory.Document) bool {
	for _, node := range document.Nodes {
		if !node.Project {
			return true
		}
	}
	return len(document.Components) > 0
}

func readWorkspaceSource(ctx context.Context, input string) (source, error) {
	if err := ctx.Err(); err != nil {
		return source{}, err
	}
	root, err := os.OpenRoot(input)
	if err != nil {
		return source{}, err
	}
	return source{path: ".", root: root}, nil
}

func readSource(ctx context.Context, input string, limit int) (source, error) {
	if err := ctx.Err(); err != nil {
		return source{}, err
	}
	resolved, err := filepath.EvalSymlinks(input)
	if err != nil {
		return source{}, err
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return source{}, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return source{}, err
	}
	if info.IsDir() {
		return readWorkspaceSource(ctx, resolved)
	}
	file, err := os.Open(resolved)
	if err != nil {
		return source{}, err
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil {
		return source{}, err
	}
	if !info.Mode().IsRegular() {
		return source{}, fmt.Errorf("POM must be a regular file")
	}
	if info.Size() > int64(limit) {
		return source{}, maven.ErrLimit
	}
	if err := ctx.Err(); err != nil {
		return source{}, err
	}
	root, err := os.OpenRoot(filepath.Dir(resolved))
	if err != nil {
		return source{}, err
	}
	return source{path: filepath.Base(resolved), root: root}, nil
}

func writeOutput(path string, data []byte, stdout io.Writer) error {
	if path == "" {
		_, err := stdout.Write(data)
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(execute(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
