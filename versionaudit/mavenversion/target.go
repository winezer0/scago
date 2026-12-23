package mavenversion

import (
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	invalidTargetJDK   = "target JDK must contain comma-separated numeric Java versions"
	productionJDKRange = "[1.7,1.9),[9,)"
)

var targetVersionPattern = regexp.MustCompile(`^[1-9][0-9]*(?:\.[0-9]+){0,3}(?:_[0-9]+)?$`)

// NormalizeJDKs validates explicit release labels and preserves patch precision.
// Java 8 and 1.8 have one canonical user-facing spelling; POM expressions are
// never rewritten. The returned order is stable for persistence and caching.
func NormalizeJDKs(input string) (string, error) {
	if strings.TrimSpace(input) == "" {
		return "", nil
	}
	var versions []string
	for _, part := range strings.Split(input, ",") {
		part = strings.TrimSpace(part)
		if !targetVersionPattern.MatchString(part) {
			return "", fmt.Errorf("%s", invalidTargetJDK)
		}
		// Bound explicit input arithmetic; the symbolic production domain itself
		// has no release ceiling. Legacy patch versions use Maven's 1.x spelling.
		majorText := strings.Split(part, ".")[0]
		major, parseErr := strconv.Atoi(majorText)
		if parseErr != nil || major == int(^uint(0)>>1) || len(part) > 64 {
			return "", fmt.Errorf("%s", invalidTargetJDK)
		}
		if major > 1 && major <= 8 && strings.ContainsAny(part, "._") {
			return "", fmt.Errorf("%s; legacy patch versions must use 1.x notation", invalidTargetJDK)
		}
		if strings.HasPrefix(part, "1.") {
			pieces := strings.Split(part, ".")
			major, err := strconv.Atoi(pieces[1])
			if err != nil || major < 1 || major > 8 {
				return "", fmt.Errorf("%s", invalidTargetJDK)
			}
			if len(pieces) == 2 {
				part = pieces[1]
			}
		}
		if !slices.Contains(versions, part) {
			versions = append(versions, part)
		}
	}
	slices.Sort(versions)
	return strings.Join(versions, ","), nil
}

// JDKTarget is a symbolic set of raw Maven runtime versions. A release label
// denotes a version family; exact patch inputs remain exact. Production policy
// includes legacy 1.7/1.8 and modern 9+, with no future release ceiling.
type JDKTarget struct {
	set   jdkSet
	label string
	raw   string
}

// ProductionJDKs returns the Java >=7 policy without confusing it with [7,).
func ProductionJDKs() JDKTarget {
	t, err := targetRange(productionJDKRange)
	if err != nil {
		panic("invalid built-in production JDK range: " + err.Error())
	}
	t.label = "Java >=7"
	return t
}

// TargetJDK parses one normalized explicit version, never a profile expression.
func TargetJDK(version string) (JDKTarget, error) {
	value, err := NormalizeJDKs(version)
	if err != nil || value == "" || strings.Contains(value, ",") {
		return JDKTarget{}, fmt.Errorf("%s", invalidTargetJDK)
	}
	parts := strings.Split(value, ".")
	if len(parts) == 1 {
		major, err := strconv.Atoi(value)
		if err != nil {
			return JDKTarget{}, err
		}
		lo, hi := value, strconv.Itoa(major+1)
		if major <= 8 {
			lo, hi = "1."+value, "1."+strconv.Itoa(major+1)
		}
		t, err := targetRange("[" + lo + "," + hi + ")")
		t.label = "Java " + value
		return t, err
	}
	if len(parts) == 2 && !strings.Contains(value, "_") {
		minor, err := strconv.Atoi(parts[1])
		if err != nil {
			return JDKTarget{}, err
		}
		if minor == int(^uint(0)>>1) {
			return JDKTarget{}, fmt.Errorf("%s", invalidTargetJDK)
		}
		t, err := targetRange("[" + value + "," + parts[0] + "." + strconv.Itoa(minor+1) + ")")
		t.label = "Java " + value
		return t, err
	}
	t, err := targetRange("[" + value + "]")
	t.label, t.raw = "Java "+value, value
	return t, err
}

func targetRange(expression string) (JDKTarget, error) {
	c, err := parseJDKSet(expression)
	if err != nil {
		return JDKTarget{}, err
	}
	return JDKTarget{set: c, label: expression}, nil
}

// Match reports any/all truth over the target. Unsupported expressions remain
// possible but not certain. Range comparisons use native Maven ordering.
func (t JDKTarget) Match(expression string) (possible, certain bool) {
	if t.raw != "" {
		match, known := MatchJDK(expression, t.raw)
		return match || !known, match && known
	}
	expression = strings.TrimSpace(expression)
	negative := false
	for strings.HasPrefix(expression, "!") {
		negative = !negative
		expression = expression[1:]
	}
	var any, all bool
	if strings.HasPrefix(expression, "[") || strings.HasPrefix(expression, "(") {
		if !supportedJDKRange(expression) {
			return true, false
		}
		c, err := parseJDKSet(expression)
		if err != nil {
			return true, false
		}
		x := t.set.intersection(c)
		any, all = !x.Empty(), x.equal(t.set)
	} else {
		any, all = t.prefixMatch(expression)
	}
	if negative {
		return !all, !any
	}
	return any, all
}

func (t JDKTarget) prefixMatch(prefix string) (bool, bool) {
	if !targetVersionPattern.MatchString(prefix) {
		return true, false
	}
	// A fixed dotted legacy prefix cannot match any modern Java release.
	if strings.HasPrefix(prefix, "1.") {
		parts := strings.Split(prefix, ".")
		if len(parts) == 2 {
			major, err := strconv.Atoi(parts[1])
			if err != nil || major == int(^uint(0)>>1) {
				return true, false
			}
			family, err := targetRange("[1." + parts[1] + ",1." + strconv.Itoa(major+1) + ")")
			if err != nil {
				return true, false
			}
			x := t.set.intersection(family.set)
			return !x.Empty(), x.equal(t.set)
		}
	}
	// Within a specific family a plain numeric prefix can be decided exactly.
	if strings.HasPrefix(t.label, "Java ") && t.label != "Java >=7" {
		v := strings.TrimPrefix(t.label, "Java ")
		if !strings.Contains(v, ".") {
			major, err := strconv.Atoi(v)
			if err != nil {
				return true, false
			}
			raw := v
			if major <= 8 {
				raw = "1." + v
			}
			if strings.HasPrefix(raw, prefix) {
				return true, true
			}
			if strings.HasPrefix(prefix, raw+".") || strings.HasPrefix(prefix, raw+"_") {
				return true, false
			}
			return false, false
		}
		if strings.HasPrefix(v, prefix) {
			return true, true
		}
	}
	if !strings.ContainsAny(prefix, "._") {
		return t.numericPrefix(prefix)
	}
	parts := strings.Split(prefix, ".")
	if len(parts) > 1 {
		major, err := strconv.Atoi(parts[0])
		if err == nil && major >= 9 {
			family, err := targetRange("[" + parts[0] + "," + strconv.Itoa(major+1) + ")")
			if err == nil {
				x := t.set.intersection(family.set)
				if x.Empty() {
					return false, false
				}
			}
		}
	}
	// Numeric prefixes such as 17 can also match future majors 170, 1700,
	// etc. Do not replace that unbounded language with a finite release list.
	return true, false
}

// Label identifies the hypothesis retained with a branch's declarations.
func (t JDKTarget) Label() string { return t.label }

func (t JDKTarget) numericPrefix(prefix string) (bool, bool) {
	start, ok := new(big.Int).SetString(prefix, 10)
	if !ok {
		return true, false
	}
	end := new(big.Int).Add(new(big.Int).Set(start), big.NewInt(1))
	var union jdkSet
	possible := false
	for {
		family, err := targetRange("[" + start.String() + "," + end.String() + ")")
		if err != nil {
			return true, false
		}
		x := t.set.intersection(family.set)
		if !x.Empty() {
			possible = true
			union = union.union(x)
			if union.equal(t.set) {
				return true, true
			}
		}
		// Decimal-prefix intervals have gaps even arbitrarily far in the
		// future. No numeric prefix covers an unbounded runtime interval.
		if possible && t.set.unbounded() {
			return true, false
		}
		start.Mul(start, big.NewInt(10))
		end.Mul(end, big.NewInt(10))
		tail, err := targetRange("[" + start.String() + ",)")
		if err != nil {
			return true, false
		}
		x = t.set.intersection(tail.set)
		if x.Empty() {
			return possible, false
		}
	}
}
