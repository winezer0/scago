package maven

// PURL returns the shared Maven package identity for an artifact extension and
// classifier. It does not apply model type aliases or resolve version ranges.
// Missing versions are preserved; missing or expression-based GA returns empty.
func (artifact Artifact) PURL() string {
	artifact = artifact.normalized()
	if !concreteIdentity(artifact) {
		return ""
	}
	dep := Dependency{Coordinate: artifactCoordinate(artifact), Type: Field{Value: artifact.Type}, Classifier: Field{Value: artifact.Classifier}}
	if artifact.Type == typeJar {
		dep.Type.Value = ""
	}
	return purl(dep.Coordinate, artifact.Version, qualifiers(dep))
}

func artifactCoordinate(artifact Artifact) Coordinate {
	return Coordinate{GroupID: Field{Present: true, Value: artifact.Group}, ArtifactID: Field{Present: true, Value: artifact.Name}, Version: Field{Present: true, Value: artifact.Version}}
}
