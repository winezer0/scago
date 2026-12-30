package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"time"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/maven"
	"github.com/winezer0/scago/mavenexec"
)

const (
	flagMavenCommand        = "maven-command"
	flagMavenHome           = "maven-home"
	flagJavaExecutable      = "java-executable"
	flagMavenCommandTimeout = "maven-command-timeout"
	commandOnlyOptions      = "Maven command options require -maven-command"
)

type commandFlags struct {
	enabled    bool
	home, java string
	timeout    time.Duration
}

func bindCommandFlags(flags *flag.FlagSet) *commandFlags {
	options := &commandFlags{}
	flags.BoolVar(&options.enabled, flagMavenCommand, false, "explicitly execute Maven inspection plugins in a private source copy; requires -allow-project-repositories")
	flags.StringVar(&options.home, flagMavenHome, "", "optional absolute Maven distribution directory; otherwise MAVEN_HOME, M2_HOME, PATH")
	flags.StringVar(&options.java, flagJavaExecutable, "", "optional absolute JDK bin/java executable; otherwise Maven uses JAVA_HOME/PATH")
	flags.DurationVar(&options.timeout, flagMavenCommandTimeout, 0, "command execution timeout; 0 uses SDK default, within total -timeout")
	return options
}

func (flags *commandFlags) resolve(ctx context.Context, sources fs.FS, options maven.ResolveOptions) (inventory.Result, error) {
	if flags.enabled {
		return mavenexec.Resolve(ctx, sources, mavenexec.Options{Resolve: options, MavenHome: flags.home, JavaExecutable: flags.java, Timeout: flags.timeout})
	}
	if flags.home != "" || flags.java != "" || flags.timeout != 0 {
		return inventory.Result{}, fmt.Errorf(commandOnlyOptions)
	}
	return maven.Resolve(ctx, sources, options)
}
