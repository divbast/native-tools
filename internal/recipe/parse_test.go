// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package recipe

import (
	"slices"
	"strings"
	"testing"
)

// TestParseHeredocs reads heredocs as BuildKit does: in RUN, COPY and ADD
// alone, on a word that starts with <<, its delimiter the whole rest of
// the word unquoted, END-OF included, so that every line up to the
// delimiter is the heredoc's and the instruction after it is its own.
func TestParseHeredocs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		file string
		// want is each instruction's lines, joined by "|".
		want []string
	}{
		{
			name: "a hyphenated delimiter",
			file: "RUN cat >/x <<END-OF\nEND\n# kept\nEND-OF\nRUN true\n",
			want: []string{"RUN cat >/x <<END-OF|END|# kept|END-OF", "RUN true"},
		},
		{
			name: "a quoted delimiter",
			file: "RUN python3 - <<'PY'\nprint(1)\nPY\nRUN true\n",
			want: []string{"RUN python3 - <<'PY'|print(1)|PY", "RUN true"},
		},
		{
			name: "tabs stripped with <<-",
			file: "RUN cat <<-EOF\n\tbody\n\tEOF\nRUN true\n",
			want: []string{"RUN cat <<-EOF|\tbody|\tEOF", "RUN true"},
		},
		{
			name: "two in one instruction",
			file: "COPY <<A <<B /dst/\na\nA\nb\nB\nRUN true\n",
			want: []string{"COPY <<A <<B /dst/|a|A|b|B", "RUN true"},
		},
		{
			name: "a quoted mark is none",
			file: "RUN echo \"<<WORD\" 'x <<OTHER'\n# a comment, dropped\nRUN true\n",
			want: []string{"RUN echo \"<<WORD\" 'x <<OTHER'", "RUN true"},
		},
		{
			name: "a here-string is none",
			file: "RUN grep -q x <<<\"${y}\"\nRUN true\n",
			want: []string{"RUN grep -q x <<<\"${y}\"", "RUN true"},
		},
		{
			name: "none outside RUN, COPY and ADD",
			file: "LABEL note <<EOF\nRUN true\n",
			want: []string{"LABEL note <<EOF", "RUN true"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, got, err := parse(tt.file)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, in := range got {
				lines = append(lines, strings.Join(in.lines, "|"))
			}
			if !slices.Equal(lines, tt.want) {
				t.Errorf("parse() = %q, want %q", lines, tt.want)
			}
		})
	}
	if _, _, err := parse("RUN cat <<EOF\nnever ended\n"); err == nil || !strings.Contains(err.Error(), "EOF") {
		t.Errorf("parse() of an open heredoc: error = %v, want one naming EOF", err)
	}
}
