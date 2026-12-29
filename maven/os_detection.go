package maven

import "strings"

const (
	osDetectedPrefix            = "os.detected."
	osDetectedName              = osDetectedPrefix + "name"
	osDetectedArch              = osDetectedPrefix + "arch"
	osDetectedClassifier        = osDetectedPrefix + "classifier"
	osDetectedBitness           = osDetectedPrefix + "bitness"
	osDetectedRelease           = osDetectedPrefix + "release"
	osDetectedReleaseVersion    = osDetectedRelease + ".version"
	osDetectedReleaseLikePrefix = osDetectedRelease + ".like."
	osClassifierWithLikes       = "os.detection.classifierWithLikes"
	osLinux                     = "linux"
)

// osToken follows Detector 1.7.1's ASCII normalization, independently of Maven
// profile OS matching. Neither operation reads the scanner host environment.
func osToken(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, value)
}

func detectedOS(value string) string {
	value = osToken(value)
	for _, rule := range []struct{ prefix, name string }{
		{"aix", "aix"}, {"hpux", "hpux"}, {"linux", osLinux},
		{"mac", "osx"}, {"osx", "osx"}, {"freebsd", "freebsd"},
		{"openbsd", "openbsd"}, {"netbsd", "netbsd"}, {"solaris", "sunos"},
		{"sunos", "sunos"}, {"windows", "windows"}, {"zos", "zos"},
	} {
		if strings.HasPrefix(value, rule.prefix) {
			return rule.name
		}
	}
	if strings.HasPrefix(value, "os400") && (len(value) == 5 || value[5] < '0' || value[5] > '9') {
		return "os400"
	}
	return ""
}

func detectedArch(value string) string {
	// Reviewed aliases are deliberately exact: e.g. arm64 is not an alias in
	// this plugin version, even if the host Go runtime uses that spelling.
	for _, rule := range []struct{ aliases, name string }{
		{"x8664 amd64 ia32e em64t x64", "x86_64"},
		{"x8632 x86 i386 i486 i586 i686 ia32 x32", "x86_32"},
		{"ia64 ia64w itanium64", "itanium_64"}, {"ia64n", "itanium_32"},
		{"sparc sparc32", "sparc_32"}, {"sparcv9 sparc64", "sparc_64"},
		{"arm arm32", "arm_32"}, {"aarch64", "aarch_64"},
		{"mips mips32", "mips_32"}, {"mipsel mips32el", "mipsel_32"},
		{"mips64", "mips_64"}, {"mips64el", "mipsel_64"},
		{"ppc ppc32", "ppc_32"}, {"ppcle ppc32le", "ppcle_32"},
		{"ppc64", "ppc_64"}, {"ppc64le", "ppcle_64"},
		{"s390", "s390_32"}, {"s390x", "s390_64"},
		{"riscv riscv32", "riscv"}, {"riscv64", "riscv64"},
		{"e2k", "e2k"}, {"loongarch64", "loongarch_64"},
	} {
		for _, alias := range strings.Fields(rule.aliases) {
			if osToken(value) == alias {
				return rule.name
			}
		}
	}
	return ""
}
