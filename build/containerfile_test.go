// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package build

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/divbast/native-tools/internal/recipe"
	"github.com/divbast/native-tools/internal/variant"
)

// read returns the repository's file at path, relative to this package.
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // G304: a file of this repository
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// stage is one stage of a Containerfile: its name, what it is FROM, and
// its lines after the FROM.
type stage struct {
	name, from string
	line       int
	lines      []string
}

// stages splits a Containerfile into its stages, in order. Lines before
// the first FROM, the global ARGs, belong to none.
func stages(containerfile string) []stage {
	var out []stage
	for i, line := range strings.Split(containerfile, "\n") {
		fields := strings.Fields(line)
		switch {
		case len(fields) >= 2 && strings.EqualFold(fields[0], "FROM"):
			s := stage{name: "(unnamed)", from: fields[1], line: i + 1}
			if n := len(fields); n >= 4 && strings.EqualFold(fields[n-2], "AS") {
				s.name = fields[n-1]
			}
			out = append(out, s)
		case len(out) > 0:
			out[len(out)-1].lines = append(out[len(out)-1].lines, line)
		}
	}
	return out
}

// recipeProblems reports each line of the Containerfile that names
// RECIPE_SHA256 other than as `ARG RECIPE_SHA256` in a stage whose name
// ends in -records. The build passes a new RECIPE_SHA256 on every edit to
// the Containerfile or the variant's file, a comment among them, and a
// stage that declares an ARG puts its value in the cache key of every step
// after the declaration: declared in a tool's build stage, any such edit
// would rebuild the tool from scratch, in a pull request's cached build
// too. In its records stage it reruns only records.sh.
func recipeProblems(containerfile string) []string {
	var problems []string
	name := ""
	for i, line := range strings.Split(containerfile, "\n") {
		trimmed := strings.TrimSpace(line)
		fields := strings.Fields(line)
		switch {
		case strings.HasPrefix(trimmed, "#"):
		case len(fields) >= 2 && strings.EqualFold(fields[0], "FROM"):
			name = "(unnamed)"
			if n := len(fields); n >= 4 && strings.EqualFold(fields[n-2], "AS") {
				name = fields[n-1]
			}
		case !strings.Contains(line, "RECIPE_SHA256"):
		case trimmed != "ARG RECIPE_SHA256":
			problems = append(problems, fmt.Sprintf("Containerfile:%d names RECIPE_SHA256 other than as ARG RECIPE_SHA256: %s", i+1, trimmed))
		case name == "":
			problems = append(problems, fmt.Sprintf("Containerfile:%d declares RECIPE_SHA256 before any stage, where every stage could take it", i+1))
		case !strings.HasSuffix(name, "-records"):
			problems = append(problems, fmt.Sprintf("Containerfile:%d declares RECIPE_SHA256 in the stage %s, not a -records stage", i+1, name))
		}
	}
	return problems
}

// TestContainerfileRecipeOnlyInRecords checks recipeProblems against the
// Containerfile, and against a tool's stages written each way it refuses.
func TestContainerfileRecipeOnlyInRecords(t *testing.T) {
	t.Parallel()
	for _, problem := range recipeProblems(read(t, "../Containerfile")) {
		t.Error(problem)
	}
	const good = "ARG TOOLCHAIN_IMAGE=x\n" +
		"FROM ${TOOLCHAIN_IMAGE} AS toolchain\n" +
		"FROM toolchain AS unrar\nRUN make\n" +
		"FROM unrar AS unrar-records\nARG RECIPE_SHA256\nRUN /tmp/records.sh\n" +
		"FROM scratch AS unrar-carrier\n"
	if got := recipeProblems(good); len(got) != 0 {
		t.Fatalf("refuses a tool's stages written as a tool's task writes them: %q", got)
	}
	for name, mutant := range map[string]string{
		"in the build stage": strings.Replace(good, "RUN make\n", "ARG RECIPE_SHA256\nRUN make\n", 1),
		"before any stage":   "ARG RECIPE_SHA256\n" + good,
		"read by a RUN":      strings.Replace(good, "RUN make\n", "RUN echo ${RECIPE_SHA256}\n", 1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if len(recipeProblems(mutant)) == 0 {
				t.Error("passes RECIPE_SHA256 " + name)
			}
		})
	}
}

// targetProblems reports each variant whose TARGET names no stage built
// FROM scratch, or one that holds no /records/ from a -records stage: a
// carrier is the tool's files and its records, nothing else.
func targetProblems(containerfile string, variants []variant.Variant) []string {
	var problems []string
	all := stages(containerfile)
	for _, v := range variants {
		at := slices.IndexFunc(all, func(s stage) bool { return s.name == v.Target })
		switch {
		case at < 0:
			problems = append(problems, fmt.Sprintf("variants/%s.env: TARGET %s names no stage of the Containerfile", v.Name, v.Target))
		case all[at].from != "scratch":
			problems = append(problems, fmt.Sprintf("variants/%s.env: TARGET %s is built FROM %s, not scratch", v.Name, v.Target, all[at].from))
		case !slices.ContainsFunc(all[at].lines, func(line string) bool {
			f := strings.Fields(line)
			return len(f) == 4 && f[0] == "COPY" && strings.HasPrefix(f[1], "--from=") && strings.HasSuffix(f[1], "-records") &&
				f[2] == "/records/" && f[3] == "/records/"
		}):
			problems = append(problems, fmt.Sprintf("variants/%s.env: TARGET %s copies no /records/ from a -records stage", v.Name, v.Target))
		}
	}
	return problems
}

// TestVariantTargetsAreCarriers checks targetProblems against every
// variant in variants/ and the Containerfile, and against a tool's stages
// written each way it refuses.
func TestVariantTargetsAreCarriers(t *testing.T) {
	t.Parallel()
	containerfile := read(t, "../Containerfile")
	in, err := variant.ReadContainerfile([]byte(containerfile))
	if err != nil {
		t.Fatal(err)
	}
	variants, err := variant.List(filepath.Join("..", "variants"), in)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range targetProblems(containerfile, variants) {
		t.Error(problem)
	}
	// The Containerfile reads as the recipe reads it, and the build can
	// take each variant's recipe, as build.yml does.
	if _, err := recipe.Of("..", []byte(containerfile), "check-elf", nil); err != nil {
		t.Errorf("the recipe cannot read the Containerfile: %v", err)
	}
	for _, v := range variants {
		env := read(t, filepath.Join("..", "variants", v.Name+".env"))
		if _, err := recipe.Of("..", []byte(containerfile), v.Target, []byte(env)); err != nil {
			t.Errorf("variants/%s.env: no recipe: %v", v.Name, err)
		}
	}

	unrar := []variant.Variant{{Name: "unrar-default", Package: "unrar", Tag: "default", Target: "unrar-carrier"}}
	const good = "FROM toolchain AS unrar\n" +
		"FROM unrar AS unrar-records\n" +
		"FROM scratch AS unrar-carrier\n" +
		"COPY --from=unrar /out/ /\n" +
		"COPY --from=unrar-records /records/ /records/\n"
	if got := targetProblems(good, unrar); len(got) != 0 {
		t.Fatalf("refuses a carrier written as a tool's task writes it: %q", got)
	}
	for name, mutant := range map[string]string{
		"no such stage":    strings.ReplaceAll(good, "unrar-carrier", "unrar-final"),
		"not from scratch": strings.Replace(good, "FROM scratch AS unrar-carrier", "FROM toolchain AS unrar-carrier", 1),
		"no records":       strings.Replace(good, "COPY --from=unrar-records /records/ /records/\n", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if len(targetProblems(mutant, unrar)) == 0 {
				t.Error("passes a carrier with " + name)
			}
		})
	}
}

// The runtime trees check-elf reads, one per consumer, each from its
// runtime image's ARG: the newest DHI Debian 13 runtime of each.
var runtimeTrees = map[string]string{
	"python3.13": "RUNTIME_PYTHON313",
	"python3.15": "RUNTIME_PYTHON315",
	"aspnetcore": "RUNTIME_ASPNETCORE",
	"node22":     "RUNTIME_NODE22",
}

// TestCheckELFStageHoldsEveryRuntimeTree checks that the Containerfile's
// first line makes every BuildKit check an error, since the lint cannot
// run them; that the toolchain is an ARG pinned by digest, as each runtime
// image is, each its own stage; and that the check-elf stage, built FROM
// scratch for a tool's stage to copy in after its build, holds each
// runtime's /usr/lib as /runtimes/<name>/usr/lib and build/check-elf.sh as
// /usr/local/bin/check-elf, and nothing else.
func TestCheckELFStageHoldsEveryRuntimeTree(t *testing.T) {
	t.Parallel()
	containerfile := read(t, "../Containerfile")
	lines := strings.Split(containerfile, "\n")
	if lines[0] != "# check=error=true" {
		t.Errorf("the Containerfile's first line is %q, not the directive # check=error=true: BuildKit reads a directive only before any other line", lines[0])
	}
	all := stages(containerfile)
	pinned := func(arg string) bool {
		return slices.ContainsFunc(lines, func(line string) bool {
			value, ok := strings.CutPrefix(line, "ARG "+arg+"=dhi.io/")
			return ok && strings.Contains(value, "-debian13") && strings.Contains(value, "@sha256:")
		})
	}
	if !pinned("TOOLCHAIN_IMAGE") || !slices.ContainsFunc(all, func(s stage) bool { return s.name == "toolchain" && s.from == "${TOOLCHAIN_IMAGE}" }) {
		t.Error("the Containerfile has no ARG TOOLCHAIN_IMAGE=dhi.io/<image>:<tag>-debian13…@sha256:<digest> and stage FROM ${TOOLCHAIN_IMAGE} AS toolchain")
	}
	at := slices.IndexFunc(all, func(s stage) bool { return s.name == "check-elf" })
	if at < 0 || all[at].from != "scratch" {
		t.Fatal("the Containerfile has no stage FROM scratch AS check-elf")
	}
	want := make([]string, 0, len(runtimeTrees)+1)
	for _, name := range slices.Sorted(maps.Keys(runtimeTrees)) {
		arg := runtimeTrees[name]
		stageName := "runtime-" + strings.ReplaceAll(name, ".", "")
		if !pinned(arg) {
			t.Errorf("the Containerfile has no ARG %s=dhi.io/<image>:<tag>-debian13@sha256:<digest>", arg)
		}
		if !slices.ContainsFunc(all, func(s stage) bool { return s.name == stageName && s.from == "${"+arg+"}" }) {
			t.Errorf("the Containerfile has no stage FROM ${%s} AS %s", arg, stageName)
		}
		want = append(want, fmt.Sprintf("COPY --from=%s /usr/lib /runtimes/%s/usr/lib", stageName, name))
	}
	want = append(want, "COPY --chmod=0755 build/check-elf.sh /usr/local/bin/check-elf")
	var got []string
	for _, line := range all[at].lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			got = append(got, trimmed)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the check-elf stage holds\n\t%q\nnot\n\t%q", got, want)
	}
}

// ffmpegListArgs are the lists build-ffmpeg reads, each an ARG.
var ffmpegListArgs = []string{
	"FFMPEG_ENABLE_DEMUXERS", "FFMPEG_ENABLE_DECODERS", "FFMPEG_ENABLE_ENCODERS", "FFMPEG_ENABLE_MUXERS",
	"FFMPEG_ENABLE_PARSERS", "FFMPEG_ENABLE_BSFS", "FFMPEG_ENABLE_FILTERS", "FFMPEG_ENABLE_PROTOCOLS",
}

// ffmpegListProblems reports each stage that runs build-ffmpeg without
// first declaring every list it reads as an ARG. A RUN sees only the ARGs
// its stage declares, so a list a variant's file set but its stage did
// not declare would reach build-ffmpeg unset: an ffprobe-only stage would
// then pass its guard against an encoder, muxer or filter list, and any
// other would fail as though the list were empty.
func ffmpegListProblems(containerfile string) []string {
	var problems []string
	for _, s := range stages(containerfile) {
		declared := map[string]bool{}
		for _, line := range s.lines {
			fields := strings.Fields(line)
			switch {
			case len(fields) == 2 && fields[0] == "ARG":
				declared[fields[1]] = true
			case len(fields) > 0 && fields[0] == "RUN" && strings.Contains(line, "build-ffmpeg "):
				for _, arg := range ffmpegListArgs {
					if !declared[arg] {
						problems = append(problems, fmt.Sprintf("the stage %s runs build-ffmpeg without declaring ARG %s first", s.name, arg))
					}
				}
			}
		}
	}
	return problems
}

// TestFFmpegStagesDeclareEveryList checks ffmpegListProblems against the
// Containerfile, and against a stage written each way it refuses.
func TestFFmpegStagesDeclareEveryList(t *testing.T) {
	t.Parallel()
	for _, problem := range ffmpegListProblems(read(t, "../Containerfile")) {
		t.Error(problem)
	}
	var good strings.Builder
	good.WriteString("FROM ffmpeg-source AS ffmpeg-x\n")
	for _, arg := range ffmpegListArgs {
		good.WriteString("ARG " + arg + "\n")
	}
	good.WriteString("RUN PROGRAMS=ffprobe build-ffmpeg --disable-network\n")
	if got := ffmpegListProblems(good.String()); len(got) != 0 {
		t.Fatalf("refuses a stage that declares every list: %q", got)
	}
	for name, mutant := range map[string]string{
		"no encoder list":      strings.Replace(good.String(), "ARG FFMPEG_ENABLE_ENCODERS\n", "", 1),
		"a list declared late": strings.Replace(good.String(), "ARG FFMPEG_ENABLE_FILTERS\n", "", 1) + "ARG FFMPEG_ENABLE_FILTERS\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if len(ffmpegListProblems(mutant)) == 0 {
				t.Error("passes a stage with " + name)
			}
		})
	}
}

// libvipsDep is one source the libvips carrier is built from: its GitHub
// repository, the stage that fetches it, and the stage that one is FROM.
type libvipsDep struct{ repo, stage, from string }

// libvipsDeps are the sources the libvips carrier is built from, each by
// the pin pair <NAME>_VERSION and <NAME>_COMMIT: libvips itself, which the
// libvips-seerr stage builds on the libvips-deps stage; the libraries the
// libvips-deps stage builds; and CMake, which the cmake stage builds for
// libheif's build. dav1d is not among them: the libvips-deps stage copies
// it in from the dav1d stage, which builds it from its own pins.
var libvipsDeps = map[string]libvipsDep{
	"LIBVIPS":    {"libvips/libvips", "libvips-seerr", "libvips-deps"},
	"LIBEXIF":    {"libexif/libexif", "libvips-deps", "toolchain"},
	"CGIF":       {"dloebl/cgif", "libvips-deps", "toolchain"},
	"IMAGEQUANT": {"lovell/libimagequant", "libvips-deps", "toolchain"},
	"LIBHEIF":    {"strukturag/libheif", "libvips-deps", "toolchain"},
	"HIGHWAY":    {"google/highway", "libvips-deps", "toolchain"},
	"UTIL_LINUX": {"util-linux/util-linux", "libvips-deps", "toolchain"},
	"SELINUX":    {"SELinuxProject/selinux", "libvips-deps", "toolchain"},
	"CMAKE":      {"Kitware/CMake", "cmake", "toolchain"},
}

// customManager is what libvipsDepsProblems reads of a custom manager of
// renovate.json.
type customManager struct {
	MatchStrings    []string `json:"matchStrings"`
	DepNameTemplate string   `json:"depNameTemplate"`
	Datasource      string   `json:"datasourceTemplate"`
	Versioning      string   `json:"versioningTemplate"`
}

// stableOnly reports whether versioning, a custom manager's
// versioningTemplate, is a regex: versioning anchored at both ends that
// reads tag, the release the Containerfile pins, and none of the shapes a
// prerelease of it takes.
func stableOnly(versioning, tag string) bool {
	pattern, ok := strings.CutPrefix(versioning, "regex:")
	if !ok || !strings.HasPrefix(pattern, "^") || !strings.HasSuffix(pattern, "$") {
		return false
	}
	re, err := regexp.Compile(pattern)
	if err != nil || !re.MatchString(tag) {
		return false
	}
	for _, prerelease := range []string{"-rc1", "rc1", "-alpha1", "-beta1", "-devel", "-dev", ".rc1"} {
		if re.MatchString(tag + prerelease) {
			return false
		}
	}
	return true
}

// libvipsDepsProblems reports each source of libvipsDeps whose pins are
// not adjacent, a tag then the commit it names; whose stage, FROM the
// stage libvipsDeps names, does not declare both and fetch through
// fetch-commit from its repository, by that commit and that tag; or whose
// pins no custom manager of renovate.json reads, as one pair from that
// repository's tags, with a versioning that reads the pinned tag and no
// prerelease of it. And it
// reports a libvips-deps stage that does not copy dav1d in from the dav1d
// stage, or CMake from the cmake stage.
func libvipsDepsProblems(containerfile, renovate string) []string {
	var problems []string
	var config struct {
		CustomManagers []customManager `json:"customManagers"`
	}
	if err := json.Unmarshal([]byte(renovate), &config); err != nil {
		return []string{fmt.Sprintf("renovate.json does not parse: %v", err)}
	}
	all := stages(containerfile)
	find := func(name, from string) (stage, bool) {
		at := slices.IndexFunc(all, func(s stage) bool { return s.name == name && s.from == from })
		if at < 0 {
			return stage{}, false
		}
		return all[at], true
	}
	deps, ok := find("libvips-deps", "toolchain")
	if !ok {
		return []string{"the Containerfile has no stage FROM toolchain AS libvips-deps"}
	}
	for _, copied := range []string{"COPY --from=dav1d /opt/dav1d ", "COPY --from=cmake /opt/cmake "} {
		if !slices.ContainsFunc(deps.lines, func(line string) bool { return strings.HasPrefix(line, copied) }) {
			problems = append(problems, fmt.Sprintf("the libvips-deps stage has no %s<dest>", copied))
		}
	}
	pair := regexp.MustCompile(`(?m)^ARG ([A-Z0-9_]+)_VERSION=(\S+)\nARG ([A-Z0-9_]+)_COMMIT=([0-9a-f]{40})$`)
	pinned := map[string]string{}
	for _, m := range pair.FindAllStringSubmatch(containerfile, -1) {
		if m[1] == m[3] {
			pinned[m[1]] = m[2]
		}
	}
	for _, name := range slices.Sorted(maps.Keys(libvipsDeps)) {
		dep := libvipsDeps[name]
		repo := dep.repo
		version, commit := name+"_VERSION", name+"_COMMIT"
		tag, ok := pinned[name]
		if !ok {
			problems = append(problems, fmt.Sprintf("the Containerfile has no ARG %s=<tag> with ARG %s=<commit> on the line beneath it", version, commit))
		}
		s, ok := find(dep.stage, dep.from)
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("the Containerfile has no stage FROM %s AS %s", dep.from, dep.stage))
		case !slices.Contains(s.lines, "ARG "+version) || !slices.Contains(s.lines, "ARG "+commit):
			problems = append(problems, fmt.Sprintf("the %s stage does not declare ARG %s and ARG %s", s.name, version, commit))
		}
		fetch := fmt.Sprintf(`fetch-commit https://github.com/%s.git "${%s}" "${%s}" `, repo, commit, version)
		if !strings.Contains(strings.Join(s.lines, "\n"), fetch) {
			problems = append(problems, fmt.Sprintf("the %s stage does not run %s<dest>", dep.stage, fetch))
		}
		want := fmt.Sprintf(`ARG %s=(?<currentValue>\S+)\nARG %s=(?<currentDigest>[0-9a-f]{40})`, version, commit)
		if !slices.ContainsFunc(config.CustomManagers, func(m customManager) bool {
			return slices.Equal(m.MatchStrings, []string{want}) && m.DepNameTemplate == repo && m.Datasource == "github-tags" &&
				stableOnly(m.Versioning, tag)
		}) {
			problems = append(problems, fmt.Sprintf("renovate.json has no custom manager matching %q from %s's github-tags whose versioning reads %s and no prerelease of it", want, repo, tag))
		}
	}
	return problems
}

// TestLibvipsDepsPinned checks libvipsDepsProblems against the
// Containerfile and renovate.json, and against each written in a way it
// refuses.
func TestLibvipsDepsPinned(t *testing.T) {
	t.Parallel()
	containerfile, renovate := read(t, "../Containerfile"), read(t, "../renovate.json")
	for _, problem := range libvipsDepsProblems(containerfile, renovate) {
		t.Error(problem)
	}
	for name, mutant := range map[string][2]string{
		"pins apart": {
			regexp.MustCompile(`(ARG CGIF_VERSION=\S+\n)`).ReplaceAllString(containerfile, "${1}ARG CGIF_NOTE=x\n"), renovate,
		},
		"a fetch by another tag": {
			strings.Replace(containerfile, `"${LIBHEIF_COMMIT}" "${LIBHEIF_VERSION}"`, `"${LIBHEIF_COMMIT}" "v1.0.0"`, 1), renovate,
		},
		"no dav1d": {
			strings.Replace(containerfile, "COPY --from=dav1d /opt/dav1d /opt/libvips-deps", "", 1), renovate,
		},
		"no manager": {
			containerfile, strings.Replace(renovate, `"lovell/libimagequant"`, `"ImageOptim/libimagequant"`, 1),
		},
		"no cmake copied in": {
			strings.Replace(containerfile, "COPY --from=cmake /opt/cmake /opt/cmake", "", 1), renovate,
		},
		"cmake fetched elsewhere": {
			strings.Replace(containerfile, "FROM toolchain AS cmake", "FROM toolchain AS cmake-build", 1), renovate,
		},
		"libvips built elsewhere": {
			strings.Replace(containerfile, "FROM libvips-deps AS libvips-seerr\n", "FROM toolchain AS libvips-seerr\n", 1), renovate,
		},
		"a manager admitting release candidates": {
			containerfile, strings.Replace(renovate,
				`"depNameTemplate": "strukturag/libheif",
      "datasourceTemplate": "github-tags",
      "versioningTemplate": "regex:^v(?<major>\\d+)\\.(?<minor>\\d+)\\.(?<patch>\\d+)$"`,
				`"depNameTemplate": "strukturag/libheif",
      "datasourceTemplate": "github-tags",
      "versioningTemplate": "regex:^v(?<major>\\d+)\\.(?<minor>\\d+)\\.(?<patch>\\d+)(-rc\\d+)?$"`, 1),
		},
		"a manager unanchored": {
			containerfile, strings.Replace(renovate,
				`"versioningTemplate": "regex:^(?<major>\\d+)\\.(?<minor>\\d+)\\.(?<patch>\\d+)$",
      "autoReplaceStringTemplate": "ARG HIGHWAY_VERSION`,
				`"versioningTemplate": "regex:^(?<major>\\d+)\\.(?<minor>\\d+)\\.(?<patch>\\d+)",
      "autoReplaceStringTemplate": "ARG HIGHWAY_VERSION`, 1),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if len(libvipsDepsProblems(mutant[0], mutant[1])) == 0 {
				t.Error("passes " + name)
			}
		})
	}
}

// libvipsOptions are the meson options the libvips-seerr stage must set,
// and libvipsOn those of them that switch something on: each loader,
// saver and library that Seerr's image optimiser can reach, and libvips'
// C++ API, which sharp links. Every other feature is off through
// -Dauto_features=disabled, so a new library in the build image can never
// switch a loader on, and the built-in formats that need no library and
// that Seerr never reads are off by name.
var (
	libvipsOn = []string{
		"-Dcgif=enabled", "-Dcplusplus=true", "-Dexif=enabled", "-Dheif=enabled", "-Dhighway=enabled", "-Dimagequant=enabled",
		"-Djpeg=enabled", "-Dlcms=enabled", "-Dnsgif=true", "-Dpng=enabled", "-Dtiff=enabled", "-Dwebp=enabled",
	}
	libvipsOff = []string{
		"-Dauto_features=disabled", "-Danalyze=false", "-Ddeprecated=false", "-Dexamples=false", "-Dintrospection=disabled",
		"-Dmodules=disabled", "-Dppm=false", "-Dqoi=false", "-Dradiance=false",
	}
)

// libvipsOptionProblems reports a libvips-seerr stage that does not run
// meson setup exactly once, shared, with every option of libvipsOff, and
// with exactly libvipsOn of the options that switch something on.
func libvipsOptionProblems(containerfile string) []string {
	all := stages(containerfile)
	at := slices.IndexFunc(all, func(s stage) bool { return s.name == "libvips-seerr" })
	if at < 0 {
		return []string{"the Containerfile has no stage libvips-seerr"}
	}
	var setups [][]string
	var run []string
	for _, line := range all[at].lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		run = append(run, strings.Fields(strings.TrimSuffix(trimmed, "\\"))...)
		if strings.HasSuffix(trimmed, "\\") {
			continue
		}
		if i := slices.Index(run, "setup"); i > 0 && strings.HasSuffix(run[i-1], "meson.py") {
			setups = append(setups, run[i:])
		}
		run = nil
	}
	if len(setups) != 1 {
		return []string{fmt.Sprintf("the libvips-seerr stage runs meson setup %d times, not once", len(setups))}
	}
	var problems []string
	on, off := map[string]bool{}, map[string]bool{}
	shared := false
	for _, arg := range setups[0] {
		arg = strings.Trim(arg, `"';`)
		switch {
		case arg == "--default-library=shared":
			shared = true
		case strings.HasPrefix(arg, "-D") && (strings.HasSuffix(arg, "=enabled") || strings.HasSuffix(arg, "=true")):
			on[arg] = true
		case strings.HasPrefix(arg, "-D") && (strings.HasSuffix(arg, "=disabled") || strings.HasSuffix(arg, "=false")):
			off[arg] = true
		}
	}
	if !shared {
		problems = append(problems, "the libvips-seerr stage's meson setup does not set --default-library=shared")
	}
	if got := slices.Sorted(maps.Keys(on)); !slices.Equal(got, libvipsOn) {
		problems = append(problems, fmt.Sprintf("the libvips-seerr stage's meson setup switches on %q, not exactly %q", got, libvipsOn))
	}
	for _, want := range libvipsOff {
		if !off[want] {
			problems = append(problems, "the libvips-seerr stage's meson setup does not set "+want)
		}
	}
	return problems
}

// TestLibvipsAutoFeaturesDisabled checks libvipsOptionProblems against the
// Containerfile, and against the stage written each way it refuses.
func TestLibvipsAutoFeaturesDisabled(t *testing.T) {
	t.Parallel()
	containerfile := read(t, "../Containerfile")
	for _, problem := range libvipsOptionProblems(containerfile) {
		t.Error(problem)
	}
	for name, mutant := range map[string]string{
		"auto features on":  strings.Replace(containerfile, "-Dauto_features=disabled", "-Dauto_features=auto", 1),
		"no auto features":  strings.Replace(containerfile, "-Dauto_features=disabled ", "", 1),
		"no cgif":           strings.Replace(containerfile, "-Dcgif=enabled ", "", 1),
		"svg on":            strings.Replace(containerfile, "-Dcgif=enabled ", "-Dcgif=enabled -Drsvg=enabled ", 1),
		"nsgif off":         strings.Replace(containerfile, "-Dnsgif=true", "-Dnsgif=false", 1),
		"ppm on":            strings.Replace(containerfile, "-Dppm=false ", "", 1),
		"qoi on":            strings.Replace(containerfile, "-Dqoi=false ", "", 1),
		"static":            strings.Replace(containerfile, "--default-library=shared", "--default-library=static", 1),
		"no stage":          strings.Replace(containerfile, "AS libvips-seerr\n", "AS libvips-build\n", 1),
		"meson setup twice": strings.Replace(containerfile, "FROM libvips-deps AS libvips-seerr\n", "FROM libvips-deps AS libvips-seerr\nRUN python3 /opt/meson/meson.py setup /tmp/x /src/x\n", 1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if mutant == containerfile {
				t.Fatal("the mutant is the Containerfile unchanged: its edit no longer applies")
			}
			if len(libvipsOptionProblems(mutant)) == 0 {
				t.Error("passes a stage with " + name)
			}
		})
	}
}

// libvipsCPPLinkProblems reports a libvips-seerr stage whose meson setup
// does not give every C++ link -Wl,-Map=/tmp/maps/ and -Wl,--cref, so that
// libvips-cpp.so.42's map ends in its cross reference table; that does not
// copy build/check-cpp-members.sh in; or that does not run it on
// libvips.so.42's map and libvips-cpp.so.42's, in that order, writing
// /tmp/linked-members, which check-pic reads.
func libvipsCPPLinkProblems(containerfile string) []string {
	all := stages(containerfile)
	at := slices.IndexFunc(all, func(s stage) bool { return s.name == "libvips-seerr" })
	if at < 0 {
		return []string{"the Containerfile has no stage libvips-seerr"}
	}
	var problems []string
	link := regexp.MustCompile(`"-Dcpp_link_args=[^"]*"`).FindAllString(strings.Join(all[at].lines, "\n"), -1)
	if len(link) != 1 {
		problems = append(problems, fmt.Sprintf("the libvips-seerr stage sets -Dcpp_link_args %d times, not once", len(link)))
	} else {
		args := strings.Fields(strings.Trim(strings.TrimPrefix(link[0], `"-Dcpp_link_args=`), `"`))
		for _, want := range []string{"-Wl,-Map=/tmp/maps/", "-Wl,--cref"} {
			if !slices.Contains(args, want) {
				problems = append(problems, "the libvips-seerr stage's -Dcpp_link_args does not hold "+want)
			}
		}
	}
	if !slices.Contains(all[at].lines, "COPY --chmod=0755 build/check-cpp-members.sh /usr/local/bin/check-cpp-members") {
		problems = append(problems, "the libvips-seerr stage does not COPY build/check-cpp-members.sh in")
	}
	if !slices.Contains(all[at].lines, `    check-cpp-members "${maps[0]}" "${cpp[0]}" /tmp/linked-members; \`) {
		problems = append(problems, "the libvips-seerr stage does not run check-cpp-members on libvips.so.42's map and libvips-cpp.so.42's")
	}
	return problems
}

// TestLibvipsCPPLinkChecked checks libvipsCPPLinkProblems against the
// Containerfile, and against the stage written each way it refuses.
func TestLibvipsCPPLinkChecked(t *testing.T) {
	t.Parallel()
	containerfile := read(t, "../Containerfile")
	for _, problem := range libvipsCPPLinkProblems(containerfile) {
		t.Error(problem)
	}
	for name, mutant := range map[string]string{
		"no cross reference": strings.Replace(containerfile, " -Wl,--cref ", " ", 1),
		"-Cref":              strings.Replace(containerfile, " -Wl,--cref ", " -Wl,-Cref ", 1),
		"no map":             strings.Replace(containerfile, " -Wl,-Map=/tmp/maps/ ", " ", 1),
		"no check copied":    strings.Replace(containerfile, "COPY --chmod=0755 build/check-cpp-members.sh /usr/local/bin/check-cpp-members\n", "", 1),
		"maps swapped":       strings.Replace(containerfile, `check-cpp-members "${maps[0]}" "${cpp[0]}"`, `check-cpp-members "${cpp[0]}" "${maps[0]}"`, 1),
		"no stage":           strings.Replace(containerfile, "AS libvips-seerr\n", "AS libvips-build\n", 1),
		"no members written": strings.Replace(containerfile, `"${cpp[0]}" /tmp/linked-members;`, `"${cpp[0]}" /tmp/other;`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if mutant == containerfile {
				t.Fatal("the mutant is the Containerfile unchanged: its edit no longer applies")
			}
			if len(libvipsCPPLinkProblems(mutant)) == 0 {
				t.Error("passes a stage with " + name)
			}
		})
	}
}

// glibPackages are the pkg-config packages of GLib, which libvips.so.42
// holds: no pkg-config file of the libvips carrier may require one, or a
// consumer's build would link a GLib of its own beside it.
var glibPackages = []string{"glib-2.0", "gobject-2.0", "gio-2.0", "gmodule-2.0", "gmodule-no-export-2.0", "gthread-2.0"}

// libvipsPkgConfigProblems reports a libvips-seerr stage that does not copy
// build/libvips/ in, and each of pcs, the pkg-config files that directory
// holds by name, that is not vips.pc.in, vips-cpp.pc.in and glib-2.0.pc.in
// exactly; that does not set prefix from ${pcfiledir}; that requires any
// package but vips, or vips from any file but vips-cpp's; whose Libs is
// not its own library alone; or, for glib-2.0.pc.in, whose Libs names any
// library at all.
func libvipsPkgConfigProblems(containerfile string, pcs map[string]string) []string {
	var problems []string
	all := stages(containerfile)
	at := slices.IndexFunc(all, func(s stage) bool { return s.name == "libvips-seerr" })
	if at < 0 || !slices.Contains(all[at].lines, "COPY build/libvips/ /tmp/pkgconfig/") {
		problems = append(problems, "the libvips-seerr stage does not COPY build/libvips/ /tmp/pkgconfig/")
	}
	want := map[string]struct{ requires, libs string }{
		"vips.pc.in":     {"", "-L${libdir} -lvips"},
		"vips-cpp.pc.in": {"vips", "-L${libdir} -lvips-cpp"},
		"glib-2.0.pc.in": {"", ""},
	}
	if got, names := slices.Sorted(maps.Keys(pcs)), slices.Sorted(maps.Keys(want)); !slices.Equal(got, names) {
		problems = append(problems, fmt.Sprintf("build/libvips/ holds %q, not %q", got, names))
	}
	for _, name := range slices.Sorted(maps.Keys(pcs)) {
		w, known := want[name]
		if !known {
			continue
		}
		fields := map[string]string{}
		for line := range strings.Lines(pcs[name]) {
			line = strings.TrimSpace(line)
			if key, value, ok := strings.Cut(line, ":"); ok && !strings.Contains(key, "=") && !strings.HasPrefix(line, "#") {
				fields[key] = strings.TrimSpace(value)
			}
		}
		if !strings.Contains(pcs[name], "\nprefix=${pcfiledir}/../..\n") {
			problems = append(problems, fmt.Sprintf("build/libvips/%s does not set prefix=${pcfiledir}/../..", name))
		}
		for _, key := range []string{"Requires", "Requires.private"} {
			for _, required := range strings.FieldsFunc(fields[key], func(r rune) bool { return r == ',' || r == ' ' }) {
				if slices.Contains(glibPackages, required) {
					problems = append(problems, fmt.Sprintf("build/libvips/%s's %s names %s, which libvips.so.42 holds", name, key, required))
				}
			}
		}
		if fields["Requires"] != w.requires || fields["Requires.private"] != "" {
			problems = append(problems, fmt.Sprintf("build/libvips/%s requires %q and privately %q, not %q alone", name, fields["Requires"], fields["Requires.private"], w.requires))
		}
		if libs, ok := fields["Libs"]; !ok || libs != w.libs || fields["Libs.private"] != "" {
			problems = append(problems, fmt.Sprintf("build/libvips/%s's Libs are %q and privately %q, not %q alone", name, libs, fields["Libs.private"], w.libs))
		}
		if name == "glib-2.0.pc.in" && strings.Contains(fields["Libs"]+" "+fields["Libs.private"], "-l") {
			problems = append(problems, "build/libvips/glib-2.0.pc.in links a library: GLib's code is libvips.so.42's")
		}
	}
	return problems
}

// TestLibvipsPkgConfig checks libvipsPkgConfigProblems against the
// Containerfile and build/libvips/, and against each written in a way it
// refuses.
func TestLibvipsPkgConfig(t *testing.T) {
	t.Parallel()
	containerfile := read(t, "../Containerfile")
	entries, err := os.ReadDir("libvips")
	if err != nil {
		t.Fatal(err)
	}
	pcs := map[string]string{}
	for _, e := range entries {
		pcs[e.Name()] = read(t, filepath.Join("libvips", e.Name()))
	}
	for _, problem := range libvipsPkgConfigProblems(containerfile, pcs) {
		t.Error(problem)
	}
	edit := func(name, old, replacement string) map[string]string {
		mutant := maps.Clone(pcs)
		mutant[name] = strings.Replace(mutant[name], old, replacement, 1)
		return mutant
	}
	for name, mutant := range map[string]struct {
		containerfile string
		pcs           map[string]string
	}{
		"vips requires glib":        {containerfile, edit("vips.pc.in", "Libs:", "Requires: glib-2.0\nLibs:")},
		"vips-cpp requires gobject": {containerfile, edit("vips-cpp.pc.in", "Requires: vips", "Requires: vips, gobject-2.0")},
		"a private glib":            {containerfile, edit("vips.pc.in", "Libs:", "Requires.private: gio-2.0\nLibs:")},
		"glib links a library":      {containerfile, edit("glib-2.0.pc.in", "Libs:", "Libs: -lglib-2.0")},
		"glib links privately":      {containerfile, edit("glib-2.0.pc.in", "Libs:", "Libs.private: -lglib-2.0\nLibs:")},
		"vips-cpp links glib":       {containerfile, edit("vips-cpp.pc.in", "-lvips-cpp", "-lvips-cpp -lglib-2.0")},
		"a fixed prefix":            {containerfile, edit("vips.pc.in", "prefix=${pcfiledir}/../..", "prefix=/usr/local")},
		"no glib-2.0.pc": {containerfile, func() map[string]string {
			m := maps.Clone(pcs)
			delete(m, "glib-2.0.pc.in")
			return m
		}()},
		"not copied in": {strings.Replace(containerfile, "COPY build/libvips/ /tmp/pkgconfig/", "", 1), pcs},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if mutant.containerfile == containerfile && maps.Equal(mutant.pcs, pcs) {
				t.Fatal("the mutant is unchanged: its edit no longer applies")
			}
			if len(libvipsPkgConfigProblems(mutant.containerfile, mutant.pcs)) == 0 {
				t.Error("passes " + name)
			}
		})
	}
}

// popplerProblems reports a Containerfile whose POPPLER_VERSION, a
// poppler-<release> tag, is not immediately followed by POPPLER_COMMIT, a
// full commit; whose poppler-changedetection stage, FROM the toolchain,
// does not declare both and fetch through fetch-commit from poppler's
// repository on freedesktop.org's GitLab, by that commit and that tag; or
// whose pins no custom manager of renovate.json reads, as one pair from
// that repository's GitLab tags, with a versioning that reads the pinned
// tag and no prerelease of it.
func popplerProblems(containerfile, renovate string) []string {
	var problems []string
	var config struct {
		CustomManagers []struct {
			customManager

			RegistryURL string `json:"registryUrlTemplate"`
		} `json:"customManagers"`
	}
	if err := json.Unmarshal([]byte(renovate), &config); err != nil {
		return []string{fmt.Sprintf("renovate.json does not parse: %v", err)}
	}
	m := regexp.MustCompile(`(?m)^ARG POPPLER_VERSION=(poppler-\S+)\nARG POPPLER_COMMIT=[0-9a-f]{40}$`).FindStringSubmatch(containerfile)
	if m == nil {
		problems = append(problems, "the Containerfile has no ARG POPPLER_VERSION=poppler-<release> with ARG POPPLER_COMMIT=<commit> on the line beneath it")
	}
	all := stages(containerfile)
	at := slices.IndexFunc(all, func(s stage) bool { return s.name == "poppler-changedetection" && s.from == "toolchain" })
	if at < 0 {
		problems = append(problems, "the Containerfile has no stage FROM toolchain AS poppler-changedetection")
	} else {
		s := all[at]
		if !slices.Contains(s.lines, "ARG POPPLER_VERSION") || !slices.Contains(s.lines, "ARG POPPLER_COMMIT") {
			problems = append(problems, "the poppler-changedetection stage does not declare ARG POPPLER_VERSION and ARG POPPLER_COMMIT")
		}
		const fetch = `fetch-commit https://gitlab.freedesktop.org/poppler/poppler.git "${POPPLER_COMMIT}" "${POPPLER_VERSION}" `
		if !strings.Contains(strings.Join(s.lines, "\n"), fetch) {
			problems = append(problems, "the poppler-changedetection stage does not run "+fetch+"<dest>")
		}
	}
	const want = `ARG POPPLER_VERSION=(?<currentValue>\S+)\nARG POPPLER_COMMIT=(?<currentDigest>[0-9a-f]{40})`
	if !slices.ContainsFunc(config.CustomManagers, func(c struct {
		customManager

		RegistryURL string `json:"registryUrlTemplate"`
	},
	) bool {
		return slices.Equal(c.MatchStrings, []string{want}) && c.DepNameTemplate == "poppler/poppler" &&
			c.Datasource == "gitlab-tags" && c.RegistryURL == "https://gitlab.freedesktop.org" &&
			m != nil && stableOnly(c.Versioning, m[1])
	}) {
		problems = append(problems, fmt.Sprintf("renovate.json has no custom manager matching %q from poppler/poppler's gitlab-tags on https://gitlab.freedesktop.org whose versioning reads the pinned tag and no prerelease of it", want))
	}
	return problems
}

// TestPopplerPins checks popplerProblems against the Containerfile and
// renovate.json, and against each written in a way it refuses.
func TestPopplerPins(t *testing.T) {
	t.Parallel()
	containerfile, renovate := read(t, "../Containerfile"), read(t, "../renovate.json")
	for _, problem := range popplerProblems(containerfile, renovate) {
		t.Error(problem)
	}
	for name, mutant := range map[string][2]string{
		"pins apart": {
			regexp.MustCompile(`(ARG POPPLER_VERSION=\S+\n)`).ReplaceAllString(containerfile, "${1}ARG POPPLER_NOTE=x\n"), renovate,
		},
		"a short commit": {
			regexp.MustCompile(`(ARG POPPLER_COMMIT=[0-9a-f]{12})[0-9a-f]{28}`).ReplaceAllString(containerfile, "${1}"), renovate,
		},
		"a tag without its prefix": {
			strings.Replace(containerfile, "ARG POPPLER_VERSION=poppler-", "ARG POPPLER_VERSION=", 1), renovate,
		},
		"a fetch by another tag": {
			strings.Replace(containerfile, `"${POPPLER_COMMIT}" "${POPPLER_VERSION}"`, `"${POPPLER_COMMIT}" "poppler-26.01.0"`, 1), renovate,
		},
		"a fetch from a mirror": {
			strings.Replace(containerfile, "https://gitlab.freedesktop.org/poppler/poppler.git", "https://github.com/freedesktop/poppler.git", 1), renovate,
		},
		"built elsewhere": {
			strings.Replace(containerfile, "FROM toolchain AS poppler-changedetection\n", "FROM toolchain AS poppler-build\n", 1), renovate,
		},
		"no manager": {
			containerfile, strings.Replace(renovate, `"depNameTemplate": "poppler/poppler"`, `"depNameTemplate": "freedesktop/poppler"`, 1),
		},
		"a manager on github": {
			containerfile, strings.Replace(renovate, `"registryUrlTemplate": "https://gitlab.freedesktop.org"`, `"registryUrlTemplate": "https://github.com"`, 1),
		},
		"a manager admitting anything": {
			containerfile, regexp.MustCompile(`"regex:\^poppler-[^"]*"`).ReplaceAllString(renovate, `"loose"`),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if mutant[0] == containerfile && mutant[1] == renovate {
				t.Fatal("the mutant is unchanged: its edit no longer applies")
			}
			if len(popplerProblems(mutant[0], mutant[1])) == 0 {
				t.Error("passes " + name)
			}
		})
	}
}

// popplerOff are the CMake options the poppler-changedetection stage must
// set, each switching off a part of poppler pdftohtml does not need, so
// that no package the build image holds can switch one on; and popplerOn
// those that must stay on: the command-line utilities, of which the stage
// installs pdftohtml alone; Brotli, for PDF streams compressed with it,
// whose decoder FreeType needs anyway; and Fontconfig, as the font
// configuration.
var (
	popplerOff = []string{
		"-DBUILD_CPP_TESTS=OFF", "-DBUILD_GTK_TESTS=OFF", "-DBUILD_MANUAL_TESTS=OFF", "-DBUILD_QT5_TESTS=OFF",
		"-DBUILD_QT6_TESTS=OFF", "-DBUILD_SHARED_LIBS=OFF", "-DENABLE_BOOST=OFF", "-DENABLE_CPP=OFF",
		"-DENABLE_GLIB=OFF", "-DENABLE_GOBJECT_INTROSPECTION=OFF", "-DENABLE_GPGME=OFF", "-DENABLE_HARFBUZZ=OFF",
		"-DENABLE_LCMS=OFF", "-DENABLE_LIBCURL=OFF", "-DENABLE_LIBJPEG=OFF", "-DENABLE_LIBOPENJPEG=OFF",
		"-DENABLE_LIBTIFF=OFF", "-DENABLE_NSS3=OFF", "-DENABLE_QT5=OFF", "-DENABLE_QT6=OFF", "-DWITH_Cairo=OFF",
		"-DWITH_PNG=OFF",
	}
	popplerOn = []string{"-DENABLE_BROTLI=ON", "-DENABLE_UTILS=ON", "-DFONT_CONFIGURATION=fontconfig"}
)

// popplerOptionProblems reports a poppler-changedetection stage that does
// not run CMake's configure step exactly once, with every option of
// popplerOff and popplerOn, and no option that switches anything else on.
func popplerOptionProblems(containerfile string) []string {
	all := stages(containerfile)
	at := slices.IndexFunc(all, func(s stage) bool { return s.name == "poppler-changedetection" })
	if at < 0 {
		return []string{"the Containerfile has no stage poppler-changedetection"}
	}
	var configures [][]string
	var run []string
	for _, line := range all[at].lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		run = append(run, strings.Fields(strings.TrimSuffix(trimmed, "\\"))...)
		if strings.HasSuffix(trimmed, "\\") {
			continue
		}
		if i := slices.Index(run, "-S"); i > 0 && strings.HasSuffix(run[i-1], "/cmake") {
			configures = append(configures, run[i:])
		}
		run = nil
	}
	if len(configures) != 1 {
		return []string{fmt.Sprintf("the poppler-changedetection stage runs CMake's configure step %d times, not once", len(configures))}
	}
	var problems []string
	set := map[string]bool{}
	for _, arg := range configures[0] {
		arg = strings.Trim(arg, `"';`)
		if !strings.HasPrefix(arg, "-D") {
			continue
		}
		set[arg] = true
		name, value, _ := strings.Cut(arg, "=")
		if strings.HasPrefix(name, "-DENABLE_") || strings.HasPrefix(name, "-DWITH_") || strings.HasPrefix(name, "-DBUILD_") {
			if value != "OFF" && !slices.Contains(popplerOn, arg) {
				problems = append(problems, fmt.Sprintf("the poppler-changedetection stage's CMake sets %s, not OFF", arg))
			}
		}
	}
	for _, want := range slices.Concat(popplerOff, popplerOn) {
		if !set[want] {
			problems = append(problems, "the poppler-changedetection stage's CMake does not set "+want)
		}
	}
	return problems
}

// TestPopplerOptionsOff checks popplerOptionProblems against the
// Containerfile, and against the stage written each way it refuses.
func TestPopplerOptionsOff(t *testing.T) {
	t.Parallel()
	containerfile := read(t, "../Containerfile")
	for _, problem := range popplerOptionProblems(containerfile) {
		t.Error(problem)
	}
	for name, mutant := range map[string]string{
		"lcms on":          strings.Replace(containerfile, "-DENABLE_LCMS=OFF", "-DENABLE_LCMS=ON", 1),
		"no qt6 option":    strings.Replace(containerfile, "-DENABLE_QT6=OFF ", "", 1),
		"openjpeg as none": strings.Replace(containerfile, "-DENABLE_LIBOPENJPEG=OFF", "-DENABLE_LIBOPENJPEG=none", 1),
		"cairo searched":   strings.Replace(containerfile, "-DWITH_Cairo=OFF", "-DWITH_Cairo=ON", 1),
		"shared":           strings.Replace(containerfile, "-DCMAKE_POSITION_INDEPENDENT_CODE=ON -DBUILD_SHARED_LIBS=OFF", "-DCMAKE_POSITION_INDEPENDENT_CODE=ON -DBUILD_SHARED_LIBS=ON", 1),
		"no utils":         strings.Replace(containerfile, "-DENABLE_UTILS=ON", "-DENABLE_UTILS=OFF", 1),
		"no brotli":        strings.Replace(containerfile, "-DENABLE_BROTLI=ON", "-DENABLE_BROTLI=OFF", 1),
		"a generic font":   strings.Replace(containerfile, "-DFONT_CONFIGURATION=fontconfig", "-DFONT_CONFIGURATION=generic", 1),
		"no stage":         strings.Replace(containerfile, "AS poppler-changedetection\n", "AS poppler-build\n", 1),
		"configured twice": strings.Replace(containerfile, "FROM toolchain AS poppler-changedetection\n", "FROM toolchain AS poppler-changedetection\nRUN /opt/cmake/bin/cmake -S /src/x -B /tmp/x\n", 1),
		"an extra feature": strings.Replace(containerfile, "-DENABLE_LCMS=OFF", "-DENABLE_LCMS=OFF -DENABLE_ZLIB_UNCOMPRESS=ON", 1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if mutant == containerfile {
				t.Fatal("the mutant is the Containerfile unchanged: its edit no longer applies")
			}
			if len(popplerOptionProblems(mutant)) == 0 {
				t.Error("passes a stage with " + name)
			}
		})
	}
}
