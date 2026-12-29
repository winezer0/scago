package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/sbom"
)

const simplePOM = `<project><modelVersion>4.0.0</modelVersion><groupId>g</groupId><artifactId>application</artifactId><version>1</version></project>`
const dependencyPOM = `<project><modelVersion>4.0.0</modelVersion><groupId>g</groupId><artifactId>application</artifactId><version>1</version><dependencies><dependency><groupId>g</groupId><artifactId>library</artifactId><version>2</version></dependency></dependencies></project>`

func missingRepository(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	return server.URL
}

func TestCLIResultsAndRoundtrip(t *testing.T) {
	for _, tc := range []struct {
		name, input, format string
		want                int
	}{
		{"empty", simplePOM, inventory.FormatJSON, exitEmpty},
		{"declarations", dependencyPOM, inventory.FormatJSON, exitPartial},
		{"standard export", dependencyPOM, sbom.FormatCycloneDXJSON, exitPartial},
		{"inactive profile", strings.Replace(simplePOM, "</project>", "<profiles><profile><id>conditional</id></profile></profiles></project>", 1), inventory.FormatJSON, exitEmpty},
		{"invalid XML", "<project>", inventory.FormatJSON, exitFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			input := filepath.Join(root, maven.DefaultPath)
			if err := os.WriteFile(input, []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			var out, diagnostics bytes.Buffer
			got := execute(context.Background(), []string{"-path", root, "-format", tc.format, "-repo", missingRepository(t)}, &out, &diagnostics)
			if got != tc.want {
				t.Fatalf("exit=%d stderr=%s", got, &diagnostics)
			}
			if tc.want == exitEmpty || tc.want == exitPartial {
				if !json.Valid(out.Bytes()) {
					t.Fatalf("invalid output: %s", &out)
				}
			}
			if tc.format == inventory.FormatJSON && tc.want == exitPartial {
				document, err := inventory.Unmarshal(out.Bytes())
				if err != nil || len(document.Components) != 1 || document.Components[0].Version != "2" {
					t.Fatalf("invalid fact output: %+v %v", document, err)
				}
			}
			readBack, err := os.ReadFile(input)
			if err != nil || string(readBack) != tc.input {
				t.Fatal("source changed")
			}
		})
	}
}

func TestCLIRejectsInvalidArgumentsAndCanceledInput(t *testing.T) {
	for _, args := range [][]string{nil, {"-path", ".", "extra"}, {"-path", ".", "-max-bytes", "0"}, {"-path", ".", "-format", "unknown"}, {"-path", ".", "-format", "scago-result-json"}, {"-unknown"}} {
		var out, diagnostics bytes.Buffer
		if got := execute(context.Background(), args, &out, &diagnostics); got != exitFailure {
			t.Fatalf("args=%v exit=%d", args, got)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, diagnostics bytes.Buffer
	if got := execute(ctx, []string{"-path", "not-read"}, &out, &diagnostics); got != exitFailure || out.Len() != 0 {
		t.Fatalf("canceled exit=%d out=%s", got, &out)
	}
	if got := execute(context.Background(), []string{"-help"}, &out, &diagnostics); got != exitComplete {
		t.Fatalf("help exit=%d", got)
	}
}

func TestCLIResultEnvelopeSurvivesFileReadback(t *testing.T) {
	for _, test := range []struct {
		name, pom, status string
		exit              int
	}{
		{"empty", simplePOM, inventory.StatusComplete, exitEmpty},
		{"declaration coverage", dependencyPOM, inventory.StatusPartial, exitPartial},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			input, output := filepath.Join(root, "pom.xml"), filepath.Join(root, "result.json")
			if err := os.WriteFile(input, []byte(test.pom), 0600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if code := execute(context.Background(), []string{"-path", input, "-out", output, "-format", "scago-json", "-repo", missingRepository(t)}, &stdout, &stderr); code != test.exit {
				t.Fatalf("exit=%d stderr=%s", code, &stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var result inventory.Result
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if result.Status != test.status || result.Origin != result.Document.Origin || result.Origin.AnalyzerID != maven.AnalyzerID {
				t.Fatalf("result=%+v", result)
			}
			if test.exit == exitPartial && len(result.AllDiagnostics()) == 0 {
				t.Fatal("partial result lost its explanation")
			}
			if stdout.Len() != 0 {
				t.Fatal("file output leaked to stdout")
			}
		})
	}
}

func TestOutputCannotOverwritePreviousResult(t *testing.T) {
	root := t.TempDir()
	input, output := filepath.Join(root, "custom-pom.xml"), filepath.Join(root, "result.json")
	if err := os.WriteFile(input, []byte(dependencyPOM), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diagnostics bytes.Buffer
	args := []string{"-path", input, "-out", output, "-repo", missingRepository(t)}
	if got := execute(context.Background(), args, &out, &diagnostics); got != exitPartial {
		t.Fatalf("exit=%d stderr=%s", got, &diagnostics)
	}
	original, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	document, err := inventory.Unmarshal(original)
	if err != nil || len(document.Components) != 1 || len(document.Components[0].Declarations) != 1 || document.Components[0].Declarations[0].Evidence[0].Location.Path != "custom-pom.xml" {
		t.Fatalf("wrong evidence: %+v %v", document, err)
	}
	if got := execute(context.Background(), args, &out, &diagnostics); got != exitFailure {
		t.Fatalf("overwrite exit=%d", got)
	}
	current, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(original, current) {
		t.Fatal("existing result overwritten")
	}
}

func TestSourceLimitsAndLinkContainment(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, maven.DefaultPath)
	if err := os.WriteFile(file, []byte(simplePOM), 0600); err != nil {
		t.Fatal(err)
	}
	if src, err := readSource(context.Background(), file, 1); err == nil {
		src.root.Close()
		t.Fatal("accepted oversized source")
	}
	outside := filepath.Join(t.TempDir(), "outside.xml")
	if err := os.WriteFile(outside, []byte(simplePOM), 0600); err != nil {
		t.Fatal(err)
	}
	linkedRoot := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(linkedRoot, maven.DefaultPath)); err != nil {
		t.Skip("symlink creation unavailable:", err)
	}
	var stdout, stderr bytes.Buffer
	if code := execute(context.Background(), []string{"-path", linkedRoot}, &stdout, &stderr); code != exitFailure {
		t.Fatalf("followed POM outside source directory: exit=%d stderr=%s", code, &stderr)
	}
	doc, err := inventory.Unmarshal(stdout.Bytes())
	if err != nil || len(doc.Nodes) != 0 || len(doc.Components) != 0 || len(doc.Analysis.Inputs) != 1 || doc.Analysis.Inputs[0].Role != inventory.InputExcluded {
		t.Fatalf("linked source was not excluded: %+v %v", doc, err)
	}
}
