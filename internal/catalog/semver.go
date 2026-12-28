package catalog

import (
	"regexp"
	"strconv"
	"strings"
)

// rcSuffix is the pre-release part of a release candidate, e.g. -rc.2.
var rcSuffix = regexp.MustCompile(`-rc\.\d+$`)

// TargetVersion returns the version a Runnel binary counts as for minVersion: a release
// candidate counts as its release (v1.1.0-rc.2 as v1.1.0), because only fixes follow it;
// every other version counts as itself.
func TargetVersion(v string) string {
	return rcSuffix.ReplaceAllString(v, "")
}

// CompareVersions compares two versions like v1.2.3 or v0.1.0-alpha.17 by the rules of
// SemVer 2.0 (pre-releases before the release, numeric parts numerically). It returns
// -1, 0 or +1. Both versions must match versionPattern.
func CompareVersions(a, b string) int {
	ac, ap := splitVersion(a)
	bc, bp := splitVersion(b)
	for i := range 3 {
		if c := compareNum(ac[i], bc[i]); c != 0 {
			return c
		}
	}
	switch {
	case ap == bp:
		return 0
	case ap == "":
		return 1
	case bp == "":
		return -1
	}
	as, bs := strings.Split(ap, "."), strings.Split(bp, ".")
	for i := range min(len(as), len(bs)) {
		if c := comparePre(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return compareNum(strconv.Itoa(len(as)), strconv.Itoa(len(bs)))
}

func splitVersion(v string) ([3]string, string) {
	v = strings.TrimPrefix(v, "v")
	core, pre, _ := strings.Cut(v, "-")
	var parts [3]string
	copy(parts[:], strings.SplitN(core, ".", 3))
	return parts, pre
}

func compareNum(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

func comparePre(a, b string) int {
	an, bn := isNum(a), isNum(b)
	switch {
	case an && bn:
		return compareNum(a, b)
	case an:
		return -1
	case bn:
		return 1
	}
	return strings.Compare(a, b)
}

func isNum(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
