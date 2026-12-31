package mavenexec

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/winezer0/processkit/processrunner"
	"github.com/winezer0/scago/inventory"
)

type resourceRunner struct {
	fixture      *fixtureCommandRunner
	mutate       bool
	cachePaths   []string
	expectedHome string
	homePaths    []string
}

func (runner *resourceRunner) Run(ctx context.Context, invocation processrunner.Invocation, options processrunner.RunOptions) (processrunner.Result, error) {
	if runner.expectedHome != "" {
		home := invocation.Environment["HOME"]
		runner.homePaths = append(runner.homePaths, home)
		data, err := os.ReadFile(filepath.Join(home, ".ssh", "config"))
		if err != nil || string(data) != runner.expectedHome {
			runner.fixture.t.Fatalf("explicit HOME inputs missing: %v", err)
		}
	}
	for _, arg := range commandArguments(runner.fixture.t, invocation) {
		if repository, ok := strings.CutPrefix(arg, "-Dmaven.repo.local="); ok {
			runner.cachePaths = append(runner.cachePaths, repository)
			if err := os.WriteFile(filepath.Join(repository, "retained-artifact"), []byte("cached"), 0600); err != nil {
				return processrunner.Result{}, err
			}
		}
	}
	if runner.mutate {
		if err := os.WriteFile(filepath.Join(invocation.Directory, "generated.txt"), []byte("project mutation"), 0600); err != nil {
			return processrunner.Result{}, err
		}
	}
	return runner.fixture.Run(ctx, invocation, options)
}

func TestExplicitHomeInputsArePrivateAndFingerprintConfiguration(t *testing.T) {
	sources, options, fixture := nativeFixture(t)
	homeFiles := fstest.MapFS{".ssh/config": {Data: []byte("private-home-one")}}
	options.HomeFiles = homeFiles
	runner := &resourceRunner{fixture: fixture, expectedHome: "private-home-one"}
	options.Runner = runner
	first, err := Resolve(t.Context(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	homeFiles[".ssh/config"].Data = []byte("private-home-two")
	runner.expectedHome = "private-home-two"
	second, err := Resolve(t.Context(), sources, options)
	if err != nil || first.Document.Resolution.Fingerprint == second.Document.Resolution.Fingerprint {
		t.Fatal("private HOME input missing from configuration fingerprint")
	}
	data, err := json.Marshal(second)
	if err != nil || strings.Contains(string(data), "private-home-two") {
		t.Fatal("private HOME content disclosed")
	}
	for _, home := range runner.homePaths {
		if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("private HOME not cleaned")
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(home), "tmp")); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("private temporary directory not cleaned")
		}
	}
}

func TestBorrowedSourceAndPersistentCacheOwnership(t *testing.T) {
	sources, options, fixture := nativeFixture(t)
	directory, cache := t.TempDir(), t.TempDir()
	for name, file := range sources {
		absolute := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, file.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	options.WorkDirectory = directory
	options.Cache = &RepositoryCache{Directory: cache, Namespace: "tenant-a/authorization-1"}
	var metrics []ResourceObservation
	options.ObserveResources = func(value ResourceObservation) { metrics = append(metrics, value) }
	runner := &resourceRunner{fixture: fixture}
	options.Runner = runner
	for i := 0; i < 2; i++ {
		result, err := Resolve(t.Context(), nil, options)
		if err != nil || result.Status != inventory.StatusComplete {
			t.Fatalf("resolve=%v status=%s diagnostics=%+v", err, result.Status, result.AllDiagnostics())
		}
		if _, err := os.Stat(filepath.Join(directory, "pom.xml")); err != nil {
			t.Fatal("caller source deleted")
		}
	}
	if len(metrics) != 2 || metrics[0].RepositoryNamespace != metrics[1].RepositoryNamespace || metrics[1].CopiedFiles != 0 || metrics[1].CopiedBytes != 0 || !metrics[1].SourceVerified || metrics[1].SourceChanged {
		t.Fatalf("warm metrics=%+v", metrics)
	}
	retained := filepath.Join(runner.cachePaths[0], "retained-artifact")
	if _, err := os.Stat(retained); err != nil {
		t.Fatal("persistent cache deleted")
	}
	options.Cache.Namespace = "tenant-b/authorization-1"
	if _, err := Resolve(t.Context(), nil, options); err != nil {
		t.Fatal(err)
	}
	if metrics[2].RepositoryNamespace == metrics[1].RepositoryNamespace {
		t.Fatal("tenant namespaces shared")
	}
	runner.mutate = true
	result, err := Resolve(t.Context(), nil, options)
	if err != nil || result.Status != inventory.StatusPartial || !metrics[3].SourceChanged {
		t.Fatalf("mutation not recorded: %v %+v", err, metrics)
	}
	if _, err := os.Stat(filepath.Join(directory, "generated.txt")); err != nil {
		t.Fatal("caller mutation removed")
	}
	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.Contains(file.Name(), treeFileSuffix) {
			t.Fatal("owned tree output not cleaned")
		}
	}
}

func TestLeaseCancellationAndRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lease")
	release, err := acquireLease(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
	defer cancel()
	if unlocked, err := acquireLease(ctx, path); !errors.Is(err, context.DeadlineExceeded) || unlocked != nil {
		t.Fatalf("competing lease=%v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	release, err = acquireLease(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}

func TestCanceledCommandReleasesBorrowedResources(t *testing.T) {
	sources, options, fixture := nativeFixture(t)
	directory := t.TempDir()
	for name, file := range sources {
		absolute := filepath.Join(directory, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, file.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	options.WorkDirectory = directory
	options.Cache = &RepositoryCache{Directory: t.TempDir(), Namespace: "cancel-test"}
	var metrics ResourceObservation
	options.ObserveResources = func(value ResourceObservation) { metrics = value }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	fixture.cancel, fixture.cancelTask = true, cancel
	if _, err := Resolve(ctx, nil, options); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
	for _, path := range []string{filepath.Join(directory, ".scago-workspace.lock"), filepath.Join(options.Cache.Directory, metrics.RepositoryNamespace, ".lease")} {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		release, err := acquireLease(ctx, path)
		cancel()
		if err != nil {
			t.Fatal("lease not released after cancellation:", err)
		}
		if err := release(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLeaseExitHelper(t *testing.T) {
	if os.Getenv("SCAGO_TEST_LEASE_HELPER") == "" {
		return
	}
	if _, err := acquireLease(context.Background(), os.Getenv("SCAGO_TEST_LEASE_HELPER")); err != nil {
		os.Exit(2)
	}
	os.Exit(9) // Deliberately skip Close: the kernel must recover the lease.
}

func TestLeaseRecoveredAfterOwnerExit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lease")
	environment, err := PrepareEnvironment(EnvironmentOptions{})
	if err != nil {
		t.Fatal(err)
	}
	environment["SCAGO_TEST_LEASE_HELPER"] = path
	result, err := processrunner.Run(t.Context(), processrunner.Invocation{Binary: os.Args[0], Args: []string{"-test.run=^TestLeaseExitHelper$"}, Environment: environment, ReplaceEnvironment: true}, processrunner.RunOptions{})
	if err == nil {
		t.Fatal("expected helper exit")
	}
	if result.ExitCode != 9 {
		t.Fatalf("lease helper did not execute: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	release, err := acquireLease(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
}

func TestIsolatedEnvironmentAndExplicitJVMOptions(t *testing.T) {
	sources, options, _ := nativeFixture(t)
	t.Setenv("SCAGO_TEST_HOST_SECRET", "must-not-inherit")
	options.IsolatedEnvironment = true
	var err error
	options.Environment, err = PrepareEnvironment(EnvironmentOptions{})
	if err != nil {
		t.Fatal(err)
	}
	options.JVMOptions = []string{"-Xmx512m", "-Djavax.net.ssl.trustStore=/private/store"}
	first, err := Resolve(t.Context(), sources, options)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SCAGO_TEST_HOST_SECRET", "changed-host")
	second, err := Resolve(t.Context(), sources, options)
	if err != nil || first.Document.Resolution.Fingerprint != second.Document.Resolution.Fingerprint {
		t.Fatal("isolated result depends on host environment")
	}
	options.JVMOptions = []string{"-Xmx768m"}
	third, err := Resolve(t.Context(), sources, options)
	if err != nil || third.Document.Resolution.Fingerprint == second.Document.Resolution.Fingerprint {
		t.Fatal("JVM options omitted from fingerprint")
	}
	options.JVMOptions = []string{"-Duser.home=/host"}
	if _, err := Resolve(t.Context(), sources, options); err == nil {
		t.Fatal("private JVM home overridden")
	}
}
