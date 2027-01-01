package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSigning(t *testing.T) {
	// The request and its signature are the example "GET Object" of the documentation of AWS for version 4 of its signatures.
	t.Run("signs a request as the documentation of the protocol does", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, "https://examplebucket.s3.amazonaws.com/test.txt", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Range", "bytes=0-9")
		sign(req, nil, "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "us-east-1", time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
		const want = "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request, SignedHeaders=host;range;x-amz-content-sha256;x-amz-date, Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
		if got := req.Header.Get("Authorization"); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	})
}

func TestComment(t *testing.T) {
	const report = "# Verification\n\n\nA copy of a row takes its value.\n\n- `click settings`\n- `shot before`\n\n  ![before](before.png)\n\n- `saveas customers.csv` → [customers.csv](customers.csv)\n- `keep connections.toml` → [connections.toml](connections.toml)\n- `shot copied The copy has the value dark`\n\n  ![The copy has the value dark](copied.png)\n\n- `shot lost pic`\n\n  ![lost](lost.png)\n"
	urls := map[string]string{"before.png": "https://e.example/before-0a.png", "copied.png": "https://e.example/copied-1b.png"}

	t.Run("of a run that passed", func(t *testing.T) {
		got := section("copy", report, urls)
		fold := strings.Index(got, "<details>")
		if fold < 0 {
			t.Fatalf("the steps are not folded away:\n%s", got)
		}
		above, steps := got[:fold], got[fold:]
		tests := []struct {
			name string
			in   string
			want string
			gone bool
		}{
			{name: "starts with whether it passed and what the run was for", in: above[:50], want: "### ✅ Passed: A copy of a row takes its value."},
			{name: "shows a picture above the steps, under what to look at in it", in: above, want: "**The copy has the value dark**\n\n![copied](https://e.example/copied-1b.png)"},
			{name: "shows a picture without a sentence under its name", in: above, want: "**`before`**\n\n![before](https://e.example/before-0a.png)"},
			{name: "shows no picture that was not uploaded", in: above, want: "lost", gone: true},
			{name: "counts the steps in the line that unfolds them", in: steps, want: "The 6 steps of <code>copy</code>"},
			{name: "names a picture in the steps without showing it twice", in: steps, want: "\n  `copied.png`\n"},
			{name: "names an exported file without a link, as it is not uploaded", in: steps, want: "→ `customers.csv`\n"},
			{name: "names the file of connections without a link, as it holds passwords", in: steps, want: "→ `connections.toml`\n"},
			{name: "leaves no link to a file beside the report", in: got, want: "](c", gone: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if strings.Contains(tt.in, tt.want) == tt.gone {
					t.Errorf("contains %q: %v, in\n%s", tt.want, !tt.gone, tt.in)
				}
			})
		}
	})

	t.Run("of a run that failed", func(t *testing.T) {
		const failed = "# Verification\n\n- `click settings`\n- **FAILED** `see 9 rows` (line 2): waited\n\n![The window when the step failed](failed.png)\n"
		got := section("copy", failed, map[string]string{"failed.png": "https://e.example/failed-2c.png"})
		tests := []struct {
			name string
			want string
		}{
			{name: "starts with that it failed, and the name of the run where it has no sentence", want: "### ❌ Failed: copy\n"},
			{name: "shows the window as it was when the step failed", want: "**The window when the step failed**\n\n![failed](https://e.example/failed-2c.png)"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if !strings.Contains(got, tt.want) {
					t.Errorf("does not contain %q:\n%s", tt.want, got)
				}
			})
		}
	})

	t.Run("of a run whose steps have brackets", func(t *testing.T) {
		const odd = "# Verification\n\n- `type SELECT '[draft'`\n- `shot before`\n\n  ![before](before.png)\n- **PANIC** in `click x` (line 3): boom\n\n```\ngoroutine 1 [running]:\n```\n"
		got := section("copy", odd, map[string]string{"before.png": "https://e.example/before-0a.png"})
		tests := []struct {
			name string
			want string
		}{
			{name: "shows the picture after a step that typed an open bracket", want: "![before](https://e.example/before-0a.png)"},
			{name: "keeps the step that typed it", want: "- `type SELECT '[draft'`\n- `shot before`"},
			{name: "takes no line of the stack of a panic for what the run was for", want: "### ❌ Failed: copy\n"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if !strings.Contains(got, tt.want) {
					t.Errorf("does not contain %q:\n%s", tt.want, got)
				}
			})
		}
	})

	t.Run("of a pull request", func(t *testing.T) {
		first := merge("", []string{"copy", "blob"}, map[string]string{"copy": "copy 1", "blob": "blob 1"})
		again := merge(first, []string{"copy", "dump"}, map[string]string{"copy": "copy 2", "dump": "dump 1"})
		tests := []struct {
			name string
			in   string
			want string
			gone bool
		}{
			{name: "starts with the mark it is found again by", in: first[:len(marker)], want: marker},
			{name: "has a section for each run, in the order given", in: first, want: "<!-- evidence:copy -->\ncopy 1\n\n<!-- evidence:blob -->\nblob 1\n"},
			{name: "replaces a run done again where it stood, keeps the others and adds a new run last", in: again, want: "<!-- evidence:copy -->\ncopy 2\n\n<!-- evidence:blob -->\nblob 1\n\n<!-- evidence:dump -->\ndump 1\n"},
			{name: "keeps nothing of the run that was replaced", in: again, want: "copy 1", gone: true},
			{name: "has its heading once", in: strings.Replace(again, "## Driven in the app", "", 1), want: "## Driven in the app", gone: true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if strings.Contains(tt.in, tt.want) == tt.gone {
					t.Errorf("contains %q: %v, in\n%s", tt.want, !tt.gone, tt.in)
				}
			})
		}
	})
}

func TestSettingsFile(t *testing.T) {
	got := parse("# the bucket\nR2_BUCKET=evidence\nexport R2_ACCOUNT_ID = \"abc\"\nR2_PUBLIC_URL='https://e.example'\n\nR2_SECRET_ACCESS_KEY=a=b\n")
	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "reads a line of a name and a value", key: "R2_BUCKET", want: "evidence"},
		{name: "reads a value in double quotes, after export and around spaces", key: "R2_ACCOUNT_ID", want: "abc"},
		{name: "reads a value in single quotes", key: "R2_PUBLIC_URL", want: "https://e.example"},
		{name: "keeps an equals sign that is in a value", key: "R2_SECRET_ACCESS_KEY", want: "a=b"},
		{name: "takes no value from a comment", key: "# the bucket", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got[tt.key] != tt.want {
				t.Errorf("got %q want %q", got[tt.key], tt.want)
			}
		})
	}
}
