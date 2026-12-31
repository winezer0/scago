package npmlock

import "errors"

const reasonRelationLimit = "npm_lock_relation_limit"

// The graph budget limits resolution work, not observations already parsed from
// the bounded lockfile. Preserve those identities and unexpanded declarations
// without looking up targets, assigning versions or inventing project edges.
func (b *builder) retainLimited(err error) error {
	if !errors.Is(err, ErrLimit) {
		return err
	}
	for _, key := range sortedKeys(b.entries) {
		if canceled := b.ctx.Err(); canceled != nil {
			return errors.Join(err, canceled)
		}
		if e := b.entries[key]; e.valid && !b.touched[key] {
			b.add(visit{key: key})
		}
	}
	for b.position < len(b.queue) {
		if canceled := b.ctx.Err(); canceled != nil {
			return errors.Join(err, canceled)
		}
		item := b.queue[b.position]
		meta := b.entries[item.entry.canonical].meta
		reqs := requirements(meta, item.state.project)
		for _, req := range reqs[b.next:] {
			b.unresolved(item, req, b.declaration(item, req), reasonRelationLimit)
		}
		b.position++
		b.next = 0
	}
	return err
}
