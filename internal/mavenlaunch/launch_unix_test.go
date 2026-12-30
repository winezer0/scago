//go:build !windows

package mavenlaunch

import (
	"reflect"
	"testing"

	"github.com/winezer0/processkit/processrunner"
)

func TestUnixLauncherRemainsDirect(t *testing.T) {
	original := processrunner.Invocation{Binary: "/tools/maven/bin/mvn", Args: []string{"-Dx=a b", "-Dx=literal&%"}, Directory: "/source", Environment: map[string]string{"JAVA_HOME": "/jdk"}}
	actual, err := Invocation(original)
	if err != nil || !reflect.DeepEqual(actual, original) {
		t.Fatalf("direct invocation changed: %+v %v", actual, err)
	}
}
