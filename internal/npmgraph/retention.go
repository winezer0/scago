package npmgraph

import "errors"

const reasonRelationLimit = "npm_lock_relation_limit"

// The graph budget limits resolution work, not observations already parsed from
// the bounded lockfile. Preserve those identities and unexpanded declarations
// without looking up targets, assigning versions or inventing project edges.
func (b *builder) retainLimited(err error) error {
	if !errors.Is(err, ErrLimit) {
		return err
	}
	reason := reasonRelationLimit
	if b.installed {
		reason = "npm_installed_relation_limit"
	}
	return b.retainFacts(err, reason, true)
}

// Retention publishes already bounded observations without any new filesystem
// access or target lookup. Interrupted installed scans also use this path.
func (b *builder) retainFacts(err error, reason string, checkCanceled bool) error {
	for _, key := range sortedKeys(b.entries) {
		if canceled := b.ctx.Err(); checkCanceled && canceled != nil {
			return errors.Join(err, canceled)
		}
		if e := b.entries[key]; e.valid && !b.touched[key] && (!b.installed || e.observed) {
			b.add(visit{key: key})
		} else if b.installed && key == b.rootKey && e.valid && !b.touched[key] {
			b.add(visit{key: key, scope: runtimeScope, project: true})
		}
	}
	for b.position < len(b.queue) {
		if canceled := b.ctx.Err(); checkCanceled && canceled != nil {
			return errors.Join(err, canceled)
		}
		item := b.queue[b.position]
		meta := b.entries[item.entry.canonical].meta
		reqs := requirements(meta, item.state.project)
		for _, req := range reqs[b.next:] {
			b.unresolved(item, req, b.declaration(item, req), reason)
		}
		b.position++
		b.next = 0
	}
	return err
}
