package inventory

const (
	ActivationConfirmed          = "confirmed"
	ActivationConditional        = "conditional"
	ActivationUnknown            = "unknown"
	MavenTargetEvaluationVersion = "maven-target-scenarios-v1"
	// FlagMavenTargetEvaluation is a CLI capability assertion. Older binaries
	// reject this flag instead of silently ignoring a new JSON policy field.
	FlagMavenTargetEvaluation = MavenTargetEvaluationVersion
	MavenTargetEvaluationHelp = "require Maven target scenario semantics v1 (capability assertion)"
)

// ActivationStatus describes reachability relative to the saved environment,
// not proof of deployment. One unconditional path takes precedence.
func ActivationStatus(declarations []Declaration) string {
	if len(declarations) == 0 {
		return ActivationUnknown
	}
	for _, d := range declarations {
		if len(d.Conditions) == 0 {
			return ActivationConfirmed
		}
	}
	return ActivationConditional
}
