// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// Package manifest reads what went into one of a carrier's images from the
// records the build wrote beside the tool, and says what moved between two
// of them.
//
// A manifest is what a merge's run and the daily rebuild compare with the
// published carrier to decide whether to publish: each publishes only when
// an architecture's manifest moved, so a merge that leaves a variant's
// carrier as it was moves no tag and asks no app for a digest bump.
//
// It holds what decides the tool's code, and nothing that differs between
// two builds of the same inputs: the variant, the architecture, the
// toolchain image's digest, for its compilers and headers; the recipe, the
// hash of what the variant's build reads (internal/recipe): the pins and
// inputs of its own stages, and on purpose not the runtime images'
// digests, which only check-elf reads; each component the carrier's SBOM
// says was built from source, with its version, the commit or sha256 of
// its source and its licence; and each binary with the libraries it needs
// at run time. It leaves out the binaries' own bytes and the records' file
// times.
package manifest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SchemaVersion is the Schema every Manifest this package makes carries.
const SchemaVersion = 1

// Manifest is what went into one variant's carrier for one architecture.
type Manifest struct {
	// Schema is SchemaVersion.
	Schema int `json:"schema"`
	// Package is the image the carrier publishes to,
	// ghcr.io/divbast/<package>, such as ffmpeg.
	Package string `json:"package"`
	// Tag is its tag there, such as bazarr.
	Tag string `json:"tag"`
	// Arch is the carrier's architecture, as OCI names it: amd64 or arm64.
	Arch string `json:"arch"`
	// Toolchain is the digest of the toolchain image the tool was built
	// in, from the Containerfile's TOOLCHAIN_IMAGE, such as sha256:b0ca….
	Toolchain string `json:"toolchain"`
	// Recipe is the sha256, in hex, of what the variant's build reads, as
	// internal/recipe computes it and the build passed it.
	Recipe string `json:"recipe"`
	// Components are what the carrier's SBOM says was built from source,
	// by name, or by name@version for a further version of one already
	// held. One is the package's own.
	Components map[string]Component `json:"components"`
	// Needs maps each ELF file the carrier holds, by its path there, to
	// the libraries it needs at run time, in the order its dynamic section
	// lists them, as check-elf read them.
	Needs map[string][]string `json:"needs"`
}

// Component is one component of a carrier's SBOM.
type Component struct {
	// Version is its version, as the SBOM gives it.
	Version string `json:"version"`
	// Source is what it was built from: commit:<sha> for a git checkout,
	// sha256:<hex> for a tarball, joined by commas, sorted, when the SBOM
	// gives more than one.
	Source string `json:"source"`
	// License is its licence: each entry of the SBOM's licenses, as an
	// SPDX expression, an SPDX id or a name, joined by " AND ".
	License string `json:"license"`
}

// String is the component as Diff shows it.
func (c Component) String() string {
	return c.Version + "@" + c.Source + " (" + c.License + ")"
}

// Variant is the manifest's variant's name, as its file is called:
// <package>-<tag>.
func (m *Manifest) Variant() string { return m.Package + "-" + m.Tag }

// The records the build writes into the carrier's /records/: build-info.txt
// by records.sh, needs.txt by check-elf, one line per ELF file, and
// sbom.cdx.json by the tool's own stage.
const (
	recordBuildInfo = "build-info.txt"
	recordNeeds     = "needs.txt"
	recordSBOM      = "sbom.cdx.json"
)

// schemaRecords are the records each schema added, by version, up to
// SchemaVersion: a manifest of one reads its own and every earlier
// version's. A schema change must add a record, or a published carrier of
// the old schema could not be told from one of the new.
var schemaRecords = [SchemaVersion + 1][]string{
	1: {recordBuildInfo, recordNeeds, recordSBOM},
}

// UnreadableError is records that do not read as a Manifest of
// SchemaVersion, because one is missing or cannot be read or parsed.
// FromRecords and FromOCIArchive return one, wrapped, for every such
// failure, and for no other.
type UnreadableError struct {
	// Schema is the newest schema whose records are all there:
	// SchemaVersion when every record is and one cannot be parsed, lower
	// for the records of a build from before the next schema, and 0 when
	// not even version 1's are all there.
	Schema int
	// Err says which records, and why.
	Err error
}

// Error is Err's message, which names the records.
func (e *UnreadableError) Error() string { return e.Err.Error() }

// Unwrap returns Err, so that errors.Is finds fs.ErrNotExist for a record
// that is missing.
func (e *UnreadableError) Unwrap() error { return e.Err }

// FromRecords reads the manifest from root, a directory holding the
// records one build wrote. Records it cannot read as a manifest of
// SchemaVersion return an error wrapping an *UnreadableError.
func FromRecords(root *os.Root) (Manifest, error) {
	return parse(root.ReadFile)
}

// parse reads the manifest from the records read returns by name.
func parse(read func(name string) ([]byte, error)) (Manifest, error) {
	files := map[string][]byte{}
	var errs []error
	present := 0
	for version := 1; version <= SchemaVersion; version++ {
		for _, name := range schemaRecords[version] {
			data, err := read(name)
			if err != nil {
				errs = append(errs, fmt.Errorf("read the record %s: %w", name, err))
				continue
			}
			files[name] = data
		}
		if len(errs) == 0 {
			present = version
		}
	}
	if err := errors.Join(errs...); err != nil {
		return Manifest{}, &UnreadableError{Schema: present, Err: err}
	}

	m, err := parseRecords(files)
	if err != nil {
		return Manifest{}, &UnreadableError{Schema: SchemaVersion, Err: err}
	}
	return m, nil
}

// parseRecords reads the manifest from files, every record by name.
func parseRecords(files map[string][]byte) (Manifest, error) {
	var errs []error
	m := Manifest{Schema: SchemaVersion}
	if err := parseBuildInfo(files[recordBuildInfo], &m); err != nil {
		errs = append(errs, err)
	}
	var err error
	if m.Needs, err = parseNeeds(files[recordNeeds]); err != nil {
		errs = append(errs, err)
	}
	if m.Components, err = parseSBOM(files[recordSBOM]); err != nil {
		errs = append(errs, err)
	}
	if _, ok := m.Components[m.Package]; m.Package != "" && m.Components != nil && !ok {
		errs = append(errs, fmt.Errorf("%s: no component is the package %s itself", recordSBOM, m.Package))
	}
	if err := errors.Join(errs...); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

var (
	// fullCommit is a git commit's SHA-1, in full.
	fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// sha256Hex is a sha256, as sha256sum prints it.
	sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// byDigest is an image reference that ends in its digest.
	byDigest    = regexp.MustCompile(`@(sha256:[0-9a-f]{64})$`)
	packageName = regexp.MustCompile(`^[a-z0-9]+$`)
	tagName     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// purlType is a package URL's type: ASCII letters, digits, '.', '+'
	// and '-', not starting with a digit, as the purl specification says.
	purlType = regexp.MustCompile(`^[A-Za-z.+-][A-Za-z0-9.+-]*$`)
	// cpe23 is a CPE 2.3 formatted string: the prefix, then the part and
	// ten more attributes, none empty, each ':' within one escaped.
	cpe23 = regexp.MustCompile(`^cpe:2\.3:[aho*-](:(\\.|[^:\\])+){10}$`)
)

// parseBuildInfo reads build-info.txt, records.sh's key=value lines, into
// m: package, tag, arch, toolchain and recipe, each once and nothing else.
func parseBuildInfo(data []byte, m *Manifest) error {
	fields := map[string]struct {
		set  func(string)
		read func(string) (string, error)
	}{
		"package":   {func(v string) { m.Package = v }, matching(packageName, "a package's name")},
		"tag":       {func(v string) { m.Tag = v }, matching(tagName, "a tag")},
		"arch":      {func(v string) { m.Arch = v }, oneOf(Arches)},
		"toolchain": {func(v string) { m.Toolchain = v }, digestOf},
		"recipe":    {func(v string) { m.Recipe = v }, matching(sha256Hex, "a sha256")},
	}
	seen := map[string]bool{}
	var errs []error
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		f, known := fields[key]
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("%s: %q is not key=value", recordBuildInfo, line))
		case !known:
			errs = append(errs, fmt.Errorf("%s: %q is not one of package, tag, arch, toolchain and recipe", recordBuildInfo, key))
		case seen[key]:
			errs = append(errs, fmt.Errorf("%s: %s is set twice", recordBuildInfo, key))
		default:
			seen[key] = true
			v, err := f.read(value)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %s: %w", recordBuildInfo, key, err))
				continue
			}
			f.set(v)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if !seen[key] {
			errs = append(errs, fmt.Errorf("%s: no %s line", recordBuildInfo, key))
		}
	}
	return errors.Join(errs...)
}

// matching returns a reader that takes a value re matches, which is what.
func matching(re *regexp.Regexp, what string) func(string) (string, error) {
	return func(v string) (string, error) {
		if !re.MatchString(v) {
			return "", fmt.Errorf("%q is not %s", v, what)
		}
		return v, nil
	}
}

// oneOf returns a reader that takes one of values.
func oneOf(values []string) func(string) (string, error) {
	return func(v string) (string, error) {
		if !slices.Contains(values, v) {
			return "", fmt.Errorf("%q is not one of %s", v, strings.Join(values, " and "))
		}
		return v, nil
	}
}

// digestOf reads an image reference and returns its digest.
func digestOf(ref string) (string, error) {
	match := byDigest.FindStringSubmatch(ref)
	if match == nil {
		return "", fmt.Errorf("%q names no sha256 digest", ref)
	}
	return match[1], nil
}

// parseNeeds reads needs.txt: for each ELF file, a line of its path in the
// carrier and then each library it needs, one space apart.
func parseNeeds(data []byte) (map[string][]string, error) {
	needs := map[string][]string{}
	var errs []error
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		path, libs := fields[0], fields[1:]
		switch _, twice := needs[path]; {
		case !strings.HasPrefix(path, "/"):
			errs = append(errs, fmt.Errorf("%s: %q is not a path in the carrier", recordNeeds, path))
		case strings.HasPrefix(path, "/records/"):
			errs = append(errs, fmt.Errorf("%s: %s is under /records/, which holds records, not binaries", recordNeeds, path))
		case twice:
			errs = append(errs, fmt.Errorf("%s: %s is listed twice", recordNeeds, path))
		default:
			needs[path] = libs
		}
	}
	if len(needs) == 0 && len(errs) == 0 {
		errs = append(errs, fmt.Errorf("%s: lists no binary", recordNeeds))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return needs, nil
}

// sbom is what this reads of a CycloneDX document.
type sbom struct {
	BOMFormat  string `json:"bomFormat"`
	Components []struct {
		Name     string `json:"name"`
		Version  string `json:"version"`
		PURL     string `json:"purl"`
		CPE      string `json:"cpe"`
		Licenses []struct {
			Expression string `json:"expression"`
			License    struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"license"`
		} `json:"licenses"`
		Hashes []struct {
			Alg     string `json:"alg"`
			Content string `json:"content"`
		} `json:"hashes"`
		Pedigree struct {
			Commits []struct {
				UID string `json:"uid"`
			} `json:"commits"`
		} `json:"pedigree"`
	} `json:"components"`
}

// parseSBOM reads sbom.cdx.json, the CycloneDX components the carrier's
// tool was built from: each with a name, a version, a licence and its
// source, as a SHA-256 of a tarball or a commit of a checkout; and a purl
// or a cpe, well formed, since divbast-scan refuses a component with
// neither, and a scanner drops one whose purl it cannot parse.
func parseSBOM(data []byte) (map[string]Component, error) {
	var doc sbom
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", recordSBOM, err)
	}
	// One document: a second after it would be read by no consumer.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: more follows the CycloneDX document", recordSBOM)
	}
	if doc.BOMFormat != "CycloneDX" {
		return nil, fmt.Errorf("%s: bomFormat is %q, not CycloneDX", recordSBOM, doc.BOMFormat)
	}
	components := map[string]Component{}
	var errs []error
	for i := range doc.Components {
		c := &doc.Components[i]
		at := fmt.Sprintf("%s: component %d (%q)", recordSBOM, i+1, c.Name)
		var sources, licences []string
		for _, h := range c.Hashes {
			if h.Alg != "SHA-256" || !sha256Hex.MatchString(h.Content) {
				errs = append(errs, fmt.Errorf("%s: the hash %s %q is not a SHA-256", at, h.Alg, h.Content))
				continue
			}
			sources = append(sources, "sha256:"+h.Content)
		}
		for _, commit := range c.Pedigree.Commits {
			if !fullCommit.MatchString(commit.UID) {
				errs = append(errs, fmt.Errorf("%s: the commit %q is not a full commit", at, commit.UID))
				continue
			}
			sources = append(sources, "commit:"+commit.UID)
		}
		for _, l := range c.Licenses {
			if v := cmp.Or(l.Expression, l.License.ID, l.License.Name); v != "" {
				licences = append(licences, v)
			}
		}
		// A Rust program can link two versions of one crate: the second
		// is held by its name and version.
		key := c.Name
		if first, ok := components[key]; ok && first.Version != c.Version {
			key += "@" + c.Version
		}
		_, twice := components[key]
		switch {
		case c.Name == "":
			errs = append(errs, fmt.Errorf("%s: no name", at))
		case twice:
			errs = append(errs, fmt.Errorf("%s: a second component of that name and version", at))
		case c.Version == "":
			errs = append(errs, fmt.Errorf("%s: no version", at))
		case len(licences) == 0:
			errs = append(errs, fmt.Errorf("%s: no licence", at))
		case len(sources) == 0:
			errs = append(errs, fmt.Errorf("%s: no source, neither a SHA-256 nor a commit", at))
		case c.PURL == "" && c.CPE == "":
			errs = append(errs, fmt.Errorf("%s: neither a purl nor a cpe, so no scanner can match it", at))
		case c.PURL != "" && !validPURL(c.PURL):
			errs = append(errs, fmt.Errorf("%s: the purl %q is not a package URL", at, c.PURL))
		case c.CPE != "" && !cpe23.MatchString(c.CPE):
			errs = append(errs, fmt.Errorf("%s: the cpe %q is not a CPE 2.3 formatted string", at, c.CPE))
		default:
			slices.Sort(sources)
			components[key] = Component{Version: c.Version, Source: strings.Join(sources, ","), License: strings.Join(licences, " AND ")}
		}
	}
	if len(doc.Components) == 0 {
		errs = append(errs, fmt.Errorf("%s: lists no component", recordSBOM))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return components, nil
}

// Diff returns what moved from a to b, one readable line per change, in
// the order the manifest's fields come, or nil when nothing did.
//
//nolint:gocritic // hugeParam: by value, so a caller sees Diff changes neither manifest
func Diff(a, b Manifest) []string {
	var lines []string
	for _, f := range []struct{ name, a, b string }{
		{"schema", strconv.Itoa(a.Schema), strconv.Itoa(b.Schema)},
		{"package", a.Package, b.Package},
		{"tag", a.Tag, b.Tag},
		{"arch", a.Arch, b.Arch},
		{"toolchain", a.Toolchain, b.Toolchain},
		{"recipe", a.Recipe, b.Recipe},
	} {
		if f.a != f.b {
			lines = append(lines, f.name+": "+f.a+" → "+f.b)
		}
	}
	lines = append(lines, diffMap("component", stringsOf(a.Components, Component.String), stringsOf(b.Components, Component.String))...)
	lines = append(lines, diffMap("binary", stringsOf(a.Needs, libraries), stringsOf(b.Needs, libraries))...)
	return lines
}

// libraries is a binary's needs as Diff shows them.
func libraries(libs []string) string {
	if len(libs) == 0 {
		return "(none)"
	}
	return strings.Join(libs, " ")
}

// stringsOf returns m with each value as str shows it.
func stringsOf[V any](m map[string]V, str func(V) string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = str(v)
	}
	return out
}

// union returns every string in any of lists, once each, sorted.
func union(lists ...[]string) []string {
	all := slices.Concat(lists...)
	slices.Sort(all)
	return slices.Compact(all)
}

func diffMap(kind string, a, b map[string]string) []string {
	var lines []string
	for _, key := range union(slices.Collect(maps.Keys(a)), slices.Collect(maps.Keys(b))) {
		va, inA := a[key]
		vb, inB := b[key]
		switch {
		case !inA:
			lines = append(lines, kind+" "+key+": added at "+vb)
		case !inB:
			lines = append(lines, kind+" "+key+": removed, was "+va)
		case va != vb:
			lines = append(lines, kind+" "+key+": "+va+" → "+vb)
		}
	}
	return lines
}

// Pair is one architecture's candidate, the manifest of what a run built,
// and the manifest of what is published for it.
type Pair struct {
	Candidate Manifest
	// Published is nil when nothing is published for the architecture, or
	// when what is published cannot be read: see Unreadable.
	Published *Manifest
	// Unreadable is set, and Published nil, when the records of what is
	// published do not read as a manifest of SchemaVersion, as a carrier's
	// built before the schema last moved: that is the error that says so.
	Unreadable *UnreadableError
}

// Arches are the architectures every carrier is built for. A publish
// pushes all of them from one run, or none.
var Arches = []string{"amd64", "arm64"}

// Changes says what moved between each architecture's published manifest
// and its candidate, as the content-change text the publish decision takes:
// each of Diff's lines after its architecture, such as "arm64: binary
// /bin/ffprobe: …", one per line; "<arch>: not published" for an
// architecture with nothing published; and "<arch>: published manifest
// unreadable (schema N)" for one whose published records are Unreadable,
// which no diff can be read from, so that the first build of a new schema
// publishes. It returns "" when nothing moved.
//
// It refuses pairs that are not exactly one for each of Arches, or whose
// manifests are for another architecture than their key: a publish that
// compared only some architectures could push one that moved alongside one
// it never looked at. It refuses a pair that is both Published and
// Unreadable, too.
func Changes(pairs map[string]Pair) (string, error) {
	var errs []error
	for _, arch := range slices.Sorted(maps.Keys(pairs)) {
		if !slices.Contains(Arches, arch) {
			errs = append(errs, fmt.Errorf("%s is not one of the architectures %s", arch, strings.Join(Arches, " and ")))
		}
	}
	var lines []string
	for _, arch := range Arches {
		p, ok := pairs[arch]
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("%s: no candidate to compare", arch))
			continue
		case p.Candidate.Arch != arch:
			errs = append(errs, fmt.Errorf("%s: the candidate is for %q", arch, p.Candidate.Arch))
			continue
		case p.Unreadable != nil && p.Published != nil:
			errs = append(errs, fmt.Errorf("%s: both a published manifest and why none could be read", arch))
			continue
		case p.Unreadable != nil:
			lines = append(lines, fmt.Sprintf("%s: published manifest unreadable (schema %d)", arch, p.Unreadable.Schema))
			continue
		case p.Published == nil:
			lines = append(lines, arch+": not published")
			continue
		case p.Published.Arch != arch:
			errs = append(errs, fmt.Errorf("%s: the published manifest is for %q", arch, p.Published.Arch))
			continue
		}
		for _, line := range Diff(*p.Published, p.Candidate) {
			lines = append(lines, arch+": "+line)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return "", err
	}
	return strings.Join(lines, "\n"), nil
}

// validPURL reports whether p reads as a package URL, as the purl
// specification gives its form: pkg:, a type, an optional namespace and a
// name, each segment percent-encoded and none empty, then optionally
// @version, ?qualifiers and #subpath. Scanners drop a component whose
// purl they cannot parse, and a scan of an SBOM that has lost one proves
// nothing about it.
func validPURL(p string) bool {
	rest, ok := strings.CutPrefix(p, "pkg:")
	if !ok {
		return false
	}
	rest, _, _ = strings.Cut(rest, "#")
	rest, _, _ = strings.Cut(rest, "?")
	rest = strings.Trim(rest, "/")
	typ, path, ok := strings.Cut(rest, "/")
	if !ok || !purlType.MatchString(typ) {
		return false
	}
	if i := strings.LastIndex(path, "@"); i >= 0 {
		version := path[i+1:]
		if _, err := url.PathUnescape(version); err != nil || version == "" {
			return false
		}
		path = path[:i]
	}
	for segment := range strings.SplitSeq(path, "/") {
		if _, err := url.PathUnescape(segment); err != nil || segment == "" {
			return false
		}
	}
	return true
}
