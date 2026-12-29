package maven

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

func TestSnapshotMetadataAccountingAndAcceptedSelection(t *testing.T) {
	options, err := prepareResolution(ResolveOptions{Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}}, Fetch: func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
		switch resource {
		case "fixture/library/1.0-SNAPSHOT/maven-metadata.xml":
			return io.NopCloser(strings.NewReader(snapshotMetadata)), nil
		case "fixture/library/1.0-SNAPSHOT/library-1.0-20261219.110000-2.pom":
			return io.NopCloser(strings.NewReader(descriptorPOM)), nil
		default:
			return nil, fs.ErrNotExist
		}
	}}})
	if err != nil {
		t.Fatal(err)
	}
	sources := newProjectSources(fstest.MapFS{}, options)
	defer sources.release()
	r := newResolution(context.Background(), sources, options)
	repository := r.repository(nil)
	for range 2 {
		result, err := repository.ResolvePOM(context.Background(), Artifact{Group: "fixture", Name: "library", Version: "1.0-SNAPSHOT"})
		if err != nil || result.POM == nil {
			t.Fatalf("result=%+v err=%v", result, err)
		}
	}
	want := int64(len(snapshotMetadata) + len(descriptorPOM))
	if sources.budget.metadata.read != want || sources.budget.metadata.retained != want || len(sources.snapshots) != 1 {
		t.Fatalf("read=%d retained=%d snapshots=%d", sources.budget.metadata.read, sources.budget.metadata.retained, len(sources.snapshots))
	}
}

func TestCoreAndWrapperInputsParticipateInMetadataAccounting(t *testing.T) {
	archive := wrapperTestArchive(t, []string{"groupId=io.takari\nartifactId=maven-wrapper\nversion=0.2.3\n"})
	for _, test := range []struct {
		name, path, body string
		core             bool
	}{
		{"core extensions", ".mvn/extensions.xml", `<extensions/>`, true},
		{"wrapper properties", ".mvn/wrapper/maven-wrapper.properties", "wrapperVersion=3.3.2\n", false},
		{"wrapper archive", ".mvn/wrapper/maven-wrapper.jar", archive, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, retainedLimit := range []int64{1, int64(len(test.body))} {
				options, err := prepareResolution(ResolveOptions{Options: Options{Path: "pom.xml"}, MetadataLimits: inventory.MavenMetadataLimits{MaxReadBytes: int64(len(test.body)), MaxRetainedBytes: retainedLimit}})
				if err != nil {
					t.Fatal(err)
				}
				sources := newProjectSources(fstest.MapFS{test.path: {Data: []byte(test.body)}}, options)
				if test.core {
					sources.readCoreExtensions(context.Background())
				} else if sources.readWrapper(context.Background()) == nil {
					t.Fatal("wrapper presence lost")
				}
				b := sources.budget.metadata
				if b.read != int64(len(test.body)) {
					t.Fatalf("source bytes not counted once: %d", b.read)
				}
				if retainedLimit == 1 && (b.retained != 0 || len(b.issues) == 0) || retainedLimit > 1 && (b.retained != int64(len(test.body)) || len(b.issues) != 0) {
					t.Fatalf("retained=%d issues=%+v", b.retained, b.issues)
				}
				sources.release()
			}
		})
	}
}

func TestExtensionProofAccountsPOMAndJAROnce(t *testing.T) {
	pom := fixtureProject("tool", "1", "")
	const jar = "reviewed-fixture-input"
	digest := func(value string) string { sum := sha256.Sum256([]byte(value)); return hex.EncodeToString(sum[:]) }
	capability := reviewedExtension{artifact: Artifact{Group: "fixture", Name: "tool", Version: "1"}, pomSHA: digest(pom), jarSHA: digest(jar), descriptor: capabilityElement}
	for _, fullReservation := range []bool{false, true} {
		calls := 0
		limit := int64(len(pom))
		if fullReservation {
			limit += int64(len(jar))
		}
		options, err := prepareResolution(ResolveOptions{MetadataLimits: inventory.MavenMetadataLimits{MaxRetainedBytes: limit}, Repository: Repository{Settings: mavenrepo.Settings{Repositories: []mavenrepo.Repository{{ID: "explicit", URL: "https://repo.example.invalid"}}}, Fetch: func(_ context.Context, _ mavenrepo.Route, resource string) (io.ReadCloser, error) {
			calls++
			if strings.HasSuffix(resource, jarExtension) {
				return io.NopCloser(strings.NewReader(jar)), nil
			}
			return io.NopCloser(strings.NewReader(pom)), nil
		}}})
		if err != nil {
			t.Fatal(err)
		}
		sources := newProjectSources(fstest.MapFS{}, options)
		r := newResolution(context.Background(), sources, options)
		proof := r.verifyExtension(capability, nil)
		if fullReservation {
			if len(proof.evidence) != 2 {
				t.Fatal("reviewed fixture proof not accepted")
			}
			r.verifyExtension(capability, nil)
			if calls != 2 || sources.budget.metadata.read != int64(len(pom)+len(jar)) || sources.budget.metadata.retained != limit {
				t.Fatal("accepted proof inputs read or charged twice")
			}
		} else if len(proof.evidence) != 0 || sources.budget.metadata.retained != int64(len(pom)) || len(sources.budget.metadata.issues) == 0 {
			t.Fatal("unreserved proof entered task cache")
		}
		sources.release()
	}
}
