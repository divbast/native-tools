// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package build

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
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
