package mavenversion

import (
	"fmt"
	"sort"
	"strings"

	"deps.dev/util/semver"
)

// jdkSet owns interval algebra only; Maven's version parser and comparator
// remain authoritative. semver.Set.Intersect turns touching open bounds into
// a unit span, so it cannot represent this target-domain operation correctly.
// Parsed versions are immutable here, and every operation allocates its result.
type jdkSet []jdkInterval
type jdkInterval struct {
	lo, hi             *semver.Version // nil means negative/positive infinity respectively.
	loClosed, hiClosed bool
}

func parseJDKSet(expression string) (jdkSet, error) {
	if _, err := semver.Maven.ParseConstraint(expression); err != nil {
		return nil, err
	}
	parts := jdkRangeParts.FindAllString(expression, -1)
	if len(parts) == 0 || strings.Join(parts, ",") != expression {
		return nil, fmt.Errorf("invalid JDK range: %s", expression)
	}
	var result jdkSet
	for _, part := range parts {
		bounds := strings.Split(part[1:len(part)-1], ",")
		span := jdkInterval{loClosed: part[0] == '[', hiClosed: part[len(part)-1] == ']'}
		if len(bounds) == 1 {
			bounds = append(bounds, bounds[0])
			span.loClosed = true
			span.hiClosed = true
		}
		if len(bounds) != 2 {
			return nil, fmt.Errorf("invalid JDK range: %s", part)
		}
		var err error
		if bounds[0] != "" {
			span.lo, err = semver.Maven.Parse(bounds[0])
			if err != nil {
				return nil, err
			}
		}
		if bounds[1] != "" {
			span.hi, err = semver.Maven.Parse(bounds[1])
			if err != nil {
				return nil, err
			}
		}
		if span.lo == nil {
			span.loClosed = false
		}
		if span.hi == nil {
			span.hiClosed = false
		}
		if span.valid() {
			result = append(result, span)
		}
	}
	return result.canonical(), nil
}

func (span jdkInterval) valid() bool {
	if span.lo == nil || span.hi == nil {
		return true
	}
	order := span.lo.Compare(span.hi)
	return order < 0 || order == 0 && span.loClosed && span.hiClosed
}

func (set jdkSet) intersection(other jdkSet) jdkSet {
	var result jdkSet
	for _, left := range set {
		for _, right := range other {
			next := left
			if order := compareLower(right.lo, next.lo); order > 0 {
				next.lo, next.loClosed = right.lo, right.loClosed
			} else if order == 0 {
				next.loClosed = next.loClosed && right.loClosed
			}
			if order := compareUpper(right.hi, next.hi); order < 0 {
				next.hi, next.hiClosed = right.hi, right.hiClosed
			} else if order == 0 {
				next.hiClosed = next.hiClosed && right.hiClosed
			}
			if next.valid() {
				result = append(result, next)
			}
		}
	}
	return result.canonical()
}

func (set jdkSet) union(other jdkSet) jdkSet {
	return append(append(jdkSet(nil), set...), other...).canonical()
}

func (set jdkSet) canonical() jdkSet {
	set = append(jdkSet(nil), set...)
	sort.SliceStable(set, func(i, j int) bool {
		order := compareLower(set[i].lo, set[j].lo)
		return order < 0 || order == 0 && set[i].loClosed && !set[j].loClosed
	})
	var result jdkSet
	for _, next := range set {
		if len(result) == 0 {
			result = append(result, next)
			continue
		}
		last := &result[len(result)-1]
		touch := last.hi == nil || next.lo == nil
		if !touch {
			order := next.lo.Compare(last.hi)
			touch = order < 0 || order == 0 && (next.loClosed || last.hiClosed)
		}
		if !touch {
			result = append(result, next)
			continue
		}
		if order := compareUpper(next.hi, last.hi); order > 0 {
			last.hi, last.hiClosed = next.hi, next.hiClosed
		} else if order == 0 {
			last.hiClosed = last.hiClosed || next.hiClosed
		}
	}
	return result
}

func compareLower(a, b *semver.Version) int {
	if a == nil {
		if b == nil {
			return 0
		}
		return -1
	}
	if b == nil {
		return 1
	}
	return a.Compare(b)
}
func compareUpper(a, b *semver.Version) int {
	if a == nil {
		if b == nil {
			return 0
		}
		return 1
	}
	if b == nil {
		return -1
	}
	return a.Compare(b)
}

func (set jdkSet) equal(other jdkSet) bool {
	if len(set) != len(other) {
		return false
	}
	for i, span := range set {
		b := other[i]
		if compareLower(span.lo, b.lo) != 0 || compareUpper(span.hi, b.hi) != 0 || span.loClosed != b.loClosed || span.hiClosed != b.hiClosed {
			return false
		}
	}
	return true
}

func (set jdkSet) Empty() bool     { return len(set) == 0 }
func (set jdkSet) unbounded() bool { return len(set) > 0 && set[len(set)-1].hi == nil }

func (set jdkSet) matches(version *semver.Version) bool {
	for _, span := range set {
		lo := span.lo == nil || version.Compare(span.lo) > 0 || version.Compare(span.lo) == 0 && span.loClosed
		hi := span.hi == nil || version.Compare(span.hi) < 0 || version.Compare(span.hi) == 0 && span.hiClosed
		if lo && hi {
			return true
		}
	}
	return false
}

func (set jdkSet) String() string {
	var result []string
	for _, span := range set {
		lo, hi, left, right := "-∞", "∞", "(", ")"
		if span.lo != nil {
			lo = span.lo.Canon(true)
		}
		if span.hi != nil {
			hi = span.hi.Canon(true)
		}
		if span.loClosed {
			left = "["
		}
		if span.hiClosed {
			right = "]"
		}
		result = append(result, left+lo+","+hi+right)
	}
	return strings.Join(result, ",")
}
