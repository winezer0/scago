package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenanalysis"
	"github.com/winezer0/scago/mavenexec"
)

const (
	flagMavenCommand        = "maven-command"
	flagMavenHome           = "maven-home"
	flagJavaExecutable      = "java-executable"
	flagMavenCommandTimeout = "maven-command-timeout"
	commandOnlyOptions      = "Maven command options require -maven-command or -maven-mode native/auto"
)

type commandFlags struct {
	enabled                                                  bool
	home, java                                               string
	timeout                                                  time.Duration
	mode, processEnvironment, cacheDirectory, cacheNamespace string
	homeFilesDirectory                                       string
	allowExecution, inheritEnvironment, useSourceDirectory   bool
	directory                                                string
	jvmOptions                                               repositories
}

func bindCommandFlags(flags *flag.FlagSet) *commandFlags {
	options := &commandFlags{}
	flags.BoolVar(&options.enabled, flagMavenCommand, false, "explicitly execute Maven inspection plugins in a private source copy; requires -allow-project-repositories")
	flags.StringVar(&options.home, flagMavenHome, "", "optional absolute Maven distribution directory; otherwise MAVEN_HOME, M2_HOME, PATH")
	flags.StringVar(&options.java, flagJavaExecutable, "", "optional absolute JDK bin/java executable; otherwise Maven uses JAVA_HOME/PATH")
	flags.DurationVar(&options.timeout, flagMavenCommandTimeout, 0, "command execution timeout; 0 uses SDK default, within total -timeout")
	flags.StringVar(&options.mode, "maven-mode", "", "static (default), native or auto; auto never grants execution permission")
	flags.BoolVar(&options.allowExecution, "allow-maven-execution", false, "permit native/auto to execute trusted project plugins; requires -allow-project-repositories")
	flags.BoolVar(&options.inheritEnvironment, "maven-inherit-environment", false, "opt into frozen host process environment for native/auto; legacy -maven-command retains this behavior")
	flags.StringVar(&options.processEnvironment, "maven-process-environment", "", "explicit process environment JSON object; new native/auto modes inherit nothing by default")
	flags.BoolVar(&options.useSourceDirectory, "maven-use-source-directory", false, "lease and execute in the caller-owned disposable -path directory without copying; Maven may modify it")
	flags.StringVar(&options.cacheDirectory, "maven-cache", "", "caller-owned persistent writable repository cache root; cannot combine with read-only local repository")
	flags.StringVar(&options.cacheNamespace, "maven-cache-namespace", "", "tenant/authorization/policy namespace required with -maven-cache")
	flags.Var(&options.jvmOptions, "maven-jvm-option", "explicit JVM memory or trust-store option; repeat as needed")
	flags.StringVar(&options.homeFilesDirectory, "maven-home-files", "", "explicit read-only directory whose files seed private HOME; host HOME is never copied implicitly")
	return options
}

func (flags *commandFlags) resolve(ctx context.Context, sources fs.FS, options maven.ResolveOptions) (inventory.Result, error) {
	report, err := flags.analyze(ctx, sources, options)
	return report.Result, err
}

func (flags *commandFlags) analyze(ctx context.Context, sources fs.FS, options maven.ResolveOptions) (mavenanalysis.Report, error) {
	mode := flags.mode
	if flags.enabled {
		if mode != "" && mode != mavenanalysis.Native {
			return mavenanalysis.Report{}, fmt.Errorf("-maven-command conflicts with -maven-mode")
		}
		mode = mavenanalysis.Native
	}
	if mode == "" || mode == mavenanalysis.Static {
		if flags.home != "" || flags.java != "" || flags.timeout != 0 || flags.processEnvironment != "" || flags.useSourceDirectory || flags.cacheDirectory != "" || flags.cacheNamespace != "" || len(flags.jvmOptions) != 0 || flags.inheritEnvironment || flags.homeFilesDirectory != "" {
			return mavenanalysis.Report{}, fmt.Errorf(commandOnlyOptions)
		}
	}
	command := mavenexec.Options{MavenHome: flags.home, JavaExecutable: flags.java, Timeout: flags.timeout, WorkDirectory: flags.directory, JVMOptions: flags.jvmOptions}
	if flags.homeFilesDirectory != "" {
		root, err := os.OpenRoot(flags.homeFilesDirectory)
		if err != nil {
			return mavenanalysis.Report{}, fmt.Errorf("private HOME inputs could not be opened")
		}
		defer root.Close()
		command.HomeFiles = root.FS()
	}
	if flags.cacheDirectory != "" || flags.cacheNamespace != "" {
		command.Cache = &mavenexec.RepositoryCache{Directory: flags.cacheDirectory, Namespace: flags.cacheNamespace}
	}
	if flags.processEnvironment != "" {
		file, err := os.Open(flags.processEnvironment)
		if err != nil {
			return mavenanalysis.Report{}, fmt.Errorf("process environment could not be read")
		}
		data, readErr := io.ReadAll(io.LimitReader(file, maxEnvironmentBytes+1))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || len(data) > maxEnvironmentBytes || json.Unmarshal(data, &command.Environment) != nil || command.Environment == nil {
			return mavenanalysis.Report{}, fmt.Errorf("invalid process environment JSON object")
		}
	}
	return mavenanalysis.Resolve(ctx, sources, mavenanalysis.Options{Resolve: options, Mode: mode, AllowExecution: flags.enabled || flags.allowExecution, InheritEnvironment: flags.enabled || flags.inheritEnvironment, Command: command})
}
