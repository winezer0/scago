package maven

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/mavenrepo"
)

const (
	bundlePluginGroup           = "org.apache.felix"
	bundlePluginName            = "maven-bundle-plugin"
	bundlePluginVersion         = "5.1.8"
	bundlePluginPOMSHA          = "abfe5e1d66f7e2679f05af7129830956079802400b54bdf7c1241b5aac63cb95"
	bundlePluginJARSHA          = "28a5ca8bb7e2c34f667c6634221f7036a04597791d9a6e456eb26a4af2eb057b"
	bundleDescriptorSHA         = "f9bf32f08ffaf83b7455ebb4e1c8c8b2fd388ac84510d91cfedaa2afa40602a2"
	diagnosticExtensionModelled = "mvn_extension_modelled"
	extensionModelledMessage    = "Verified declarative Maven extension: bundle lifecycle and JAR artifact handler, no default classifier and includesDependencies=false; dependency graph semantics are modelled without running build goals."
	extensionResourcePrefix     = "extension:"
	jarExtension                = ".jar"
	capabilityElement           = "META-INF/plexus/components.xml"
)

type reviewedExtension struct {
	artifact       Artifact
	pomSHA, jarSHA string
	descriptor     string
	effect         extensionEffect
	message        string
}

type extensionProof struct {
	evidence    []inventory.Reference
	diagnostics []inventory.Diagnostic
}

// Exact POM/JAR proofs and reviewed registration semantics are both required.
// Unknown versions, custom classpaths and core loading cannot reuse a review.
func extensionCapability(extension modelExtension) (reviewedExtension, bool) {
	artifact := dependencyArtifact(Dependency{Coordinate: extension.Coordinate})
	active := extension.kind == extensionBuildKind || extension.kind == extensionPluginKind && strings.EqualFold(text(extension.enabled), "true")
	if !active || extension.customDependencies {
		return reviewedExtension{}, false
	}
	for _, capability := range reviewedExtensions() {
		if capability.artifact.gav() == artifact.gav() {
			return capability, true
		}
	}
	return reviewedExtension{}, false
}

type sessionExtension struct {
	effect     extensionEffect
	diagnostic inventory.Diagnostic
}

func (r *resolution) projectExtensions(model *effectiveModel) (map[string]artifactType, []inventory.Diagnostic, []sessionExtension) {
	model.demandExtensions()
	types := map[string]artifactType{}
	var issues []inventory.Diagnostic
	var sessionIssues []sessionExtension
	for _, extension := range model.activeExtensions() {
		capability, supported := extensionCapability(extension)
		var proof extensionProof
		if supported {
			proof = r.verifyExtension(capability, model.repositories)
		}
		issues = append(issues, proof.diagnostics...)
		if len(proof.evidence) == 0 {
			issues = append(issues, extensionDiagnostic(extension, dependencyArtifact(Dependency{Coordinate: extension.Coordinate}).gav(), true))
			continue
		}
		evidence := append([]inventory.Reference{extension.reference}, proof.evidence...)
		if capability.effect == extensionBundleHandler {
			types[typeBundle] = artifactType{extension: typeJar, evidence: evidence}
		}
		issue := diagnostic(diagnosticExtensionModelled, capability.message, extension.reference.Location.Path)
		issue.Profile, issue.Evidence = extension.profile, evidence
		issue.Category, issue.CoverageImpact = inventory.DiagnosticPolicy, inventory.CoverageNone
		if capability.effect == extensionSessionInterpolation {
			sessionIssues = append(sessionIssues, sessionExtension{effect: capability.effect, diagnostic: issue})
			continue
		}
		issues = append(issues, issue)
	}
	return types, issues, sessionIssues
}

// Accepted verification is task-local and credential/routing-scoped. Failures
// are not cached. JAR bytes are bounded and hashed, never loaded or executed.
func (r *resolution) verifyExtension(capability reviewedExtension, repositories []mavenrepo.Repository) extensionProof {
	repository := r.repository(repositories)
	if repository.Offline || repository.Fetch == nil {
		return extensionProof{}
	}
	key := capability.proofKey(repository.Settings)
	if proof := r.sources.extensionArtifacts[key]; len(proof.evidence) > 0 {
		return proof
	}
	if !r.sources.budget.admitModel(key) {
		return extensionProof{diagnostics: []inventory.Diagnostic{budgetDiagnostic(capability.artifact.gav())}}
	}
	if repository.MaxBytes == 0 {
		repository.MaxBytes = DefaultMaxBytes
	}
	if repository.MaxDepth == 0 {
		repository.MaxDepth = DefaultMaxDepth
	}
	if repository.AttemptTimeout == 0 {
		repository.AttemptTimeout = defaultAttemptTimeout
	}
	repository.session = r.sources
	for _, route := range mavenrepo.Routes(repository.Settings.Repositories, repository.Settings.Mirrors, repository.Settings.Servers) {
		if !route.Repository.Allows(false) {
			continue
		}
		model, err := repository.readPOM(r.ctx, route, capability.artifact, capability.artifact.pomPath(capability.artifact.Version), func(p POM, a Artifact, snapshot string) error {
			if snapshot != capability.pomSHA {
				return invalidMetadata()
			}
			return validateDescriptor(p, a)
		})
		if err != nil || model.POM == nil {
			continue
		}
		resource := capability.artifact.directory() + "/" + capability.artifact.Name + "-" + capability.artifact.Version + jarExtension
		data, cleanup, err := repository.read(r.ctx, route, resource)
		if err != nil || r.ctx.Err() != nil {
			continue
		}
		digest := sha256.Sum256(data)
		if hex.EncodeToString(digest[:]) != capability.jarSHA {
			continue
		}
		if err := r.sources.budget.metadata.retain(descriptorSourceKey(route, resource), resource, int64(len(data))); err != nil {
			continue
		}
		proof := extensionProof{evidence: []inventory.Reference{sourceReference(capability.artifact.gav(), capability.pomSHA, r.options.Origin), sourceReference(capability.artifact.gav()+jarExtension, capability.jarSHA, r.options.Origin)}, diagnostics: model.Diagnostics}
		proof.evidence[1].NodeID = capability.descriptor
		if cleanup {
			proof.diagnostics = append(proof.diagnostics, cleanupDiagnostic(capability.artifact))
		}
		if r.sources.extensionArtifacts == nil {
			r.sources.extensionArtifacts = map[string]extensionProof{}
		}
		r.sources.extensionArtifacts[key] = proof
		return proof
	}
	return extensionProof{}
}

func (capability reviewedExtension) proofKey(settings mavenrepo.Settings) string {
	return extensionResourcePrefix + capability.artifact.gav() + ":" + repositoryKey(settings) + ":" + capability.pomSHA + ":" + capability.jarSHA + ":" + capability.descriptor
}
