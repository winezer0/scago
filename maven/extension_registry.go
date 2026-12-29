package maven

// This registry describes reviewed published implementations, not trusted names.
// The shared verifier still checks actual POM/JAR bytes for every task/routing
// context. Review sources, registration digests and limitations are documented in
// implementation-notes.md. No plugin goals or extension classes are executed.
type extensionEffect string

const (
	extensionBundleHandler        extensionEffect = "bundle_handler"
	extensionGraphNeutral         extensionEffect = "graph_neutral"
	extensionSessionInterpolation extensionEffect = "session_interpolation"
	sisuComponentIndex                            = "META-INF/sisu/javax.inject.Named"
	scmExtensionMessage                           = "Verified Maven SCM service/provider registration; it does not transform project dependencies or artifact handlers. SCM operations are not executed."
	wagonExtensionMessage                         = "Verified gitsite Wagon transport registration; it does not transform project dependencies or artifact handlers. Repository acquisition uses the caller-owned fetcher; site transport is not executed."
	stagingExtensionMessage                       = "Verified Nexus staging lifecycle participant rewrites deploy plugin executions only; project dependency and artifact handler semantics are unchanged. Deployment goals are not executed."
	osExtensionMessage                            = "Verified os-maven-plugin afterProjectsRead dependency interpolation and repository-session properties are modelled from explicit target facts; unresolved detected properties are reported only for retained dependencies. Build goals are not executed."
)

func reviewedExtensions() []reviewedExtension {
	return []reviewedExtension{
		{artifact: Artifact{Group: bundlePluginGroup, Name: bundlePluginName, Version: bundlePluginVersion}, pomSHA: bundlePluginPOMSHA, jarSHA: bundlePluginJARSHA,
			descriptor: capabilityElement, effect: extensionBundleHandler, message: extensionModelledMessage},
		{artifact: Artifact{Group: bundlePluginGroup, Name: bundlePluginName, Version: "5.1.9"},
			pomSHA: "5b85e06c7edaef3430c3dfd43e7ae165914a8a7b3cf94f61aa92b9a3f1307890", jarSHA: "d5379a3b8dd9b898c2953a1efea780cb5dc06029399ac492bbca13d65aa28eaf",
			descriptor: capabilityElement, effect: extensionBundleHandler, message: extensionModelledMessage},
		{artifact: Artifact{Group: "org.apache.maven.scm", Name: "maven-scm-manager-plexus", Version: "2.0.1"},
			pomSHA: "96540f0fe3708c6a017fccc5a46343dd1ba092492c2c294689d5cf7b5fd02743", jarSHA: "ae8c53b300a42815d6ad12f8f3b80ca2066e9f0d949f658fc6148e6cc72bad06",
			descriptor: sisuComponentIndex, effect: extensionGraphNeutral, message: scmExtensionMessage},
		{artifact: Artifact{Group: "org.apache.maven.scm", Name: "maven-scm-provider-gitexe", Version: "2.0.1"},
			pomSHA: "4c23df6b2cb737760745966e999284992e975dbe5944380b0d1bc397d4b1e8e6", jarSHA: "e6844028479820826db3c1bca6bbab3e02d0933526c65a707a1165a449ed03ac",
			descriptor: sisuComponentIndex, effect: extensionGraphNeutral, message: scmExtensionMessage},
		{artifact: Artifact{Group: "org.kathrynhuxtable.maven.wagon", Name: "wagon-gitsite", Version: "0.3.1"},
			pomSHA: "8cb44adf479ed2fbd0601f4370e9507111b346905f0c86519666059e43683de0", jarSHA: "636047154b24670c92fbe89f846cd7130e25795961604f175a6e8dfc6157843e",
			descriptor: capabilityElement, effect: extensionGraphNeutral, message: wagonExtensionMessage},
		{artifact: Artifact{Group: "org.sonatype.plugins", Name: "nexus-staging-maven-plugin", Version: "1.6.13"},
			pomSHA: "262d31d3d988d1c417137da71356f59ef9d8a6479f679c036a406e61a4fa49f5", jarSHA: "308699bfb8ceda2b261113bbae36661a56c3b0c2b900828332e05f3cdee38de2",
			descriptor: capabilityElement, effect: extensionGraphNeutral, message: stagingExtensionMessage},
		{artifact: Artifact{Group: "kr.motd.maven", Name: "os-maven-plugin", Version: "1.7.1"},
			pomSHA: "4b758004422b9633dd318f29e784f1d180bd8a5920cd50af1930861f6d6a5476", jarSHA: "f47aeef86821e52b2b18758978bd045f03d722292e32e747082122c6228952e0",
			descriptor: capabilityElement, effect: extensionSessionInterpolation, message: osExtensionMessage},
	}
}
