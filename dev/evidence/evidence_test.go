package main

import (
	"net/http"
	"slices"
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
	const report = "- `shot chosen`\n\n  ![chosen](chosen.png)\n\n- `saveas customers.csv` → [customers.csv](customers.csv)\n- `keep connections.toml` → [connections.toml](connections.toml)\n- `shot chosen`\n\n  ![again](chosen.png)\n- see [the docs](https://example.com/a.png)\n  ![after save](after save.png)\n"
	urls := map[string]string{"chosen.png": "https://e.example/pr-1/run/chosen-0a1b2c3d.png"}

	t.Run("uploads each picture of the report once, and no other file", func(t *testing.T) {
		if got, want := shown(report), []string{"chosen.png", "after save.png"}; !slices.Equal(got, want) {
			t.Errorf("got %q want %q", got, want)
		}
	})
	got := rewrite(report, urls)
	tests := []struct {
		name string
		want string
		gone bool
	}{
		{name: "shows a picture from the address it was uploaded to", want: "![chosen](https://e.example/pr-1/run/chosen-0a1b2c3d.png)"},
		{name: "names an exported file without a link, as it is not uploaded", want: "→ `customers.csv`\n"},
		{name: "names the file of connections without a link, as it holds passwords", want: "→ `connections.toml`\n"},
		{name: "leaves no link to a file beside the report", want: "](c", gone: true},
		{name: "keeps a link that leads elsewhere", want: "[the docs](https://example.com/a.png)"},
		{name: "names a picture that was not uploaded without a link, whatever its name", want: "`after save.png`"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Contains(got, tt.want) == tt.gone {
				t.Errorf("contains %q: %v, in\n%s", tt.want, !tt.gone, got)
			}
		})
	}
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
