// Command evidence puts the pictures and the report of a run of dev/verify where a pull request can show them,
// a bucket of Cloudflare R2 that is read by anyone, and prints the report as a comment with the pictures in it.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const usage = `evidence uploads the pictures and the report of runs of dev/verify, and writes them to a pull request.

  go run ./dev/evidence -pr 215 -post build/evidence/copy build/evidence/blob

A pull request has one comment of evidence, with a section for each run: whether it passed and what it was for,
its pictures with what to look at in each, and its steps folded away.
With -post a run posted before is replaced in that comment, and the other runs stay. Without it the comment is printed.

It uploads report.md and the pictures the report shows, and nothing else: no export, no dump, no database
and no connections.toml, which the steps name without a link.
Anyone can read what it uploads, and the report has the text of every step, what a step typed included.
So a run to upload shows the data of dev/db alone, and types no password but those of dev/pixelrow/config.toml.

The bucket and its keys are read from ~/.config/pixelrow-dev/.env, a file outside the repository
that only its owner may read (chmod 600), with a line for each:

  R2_ACCOUNT_ID=          the account of Cloudflare the bucket is in
  R2_ACCESS_KEY_ID=       a token of R2 that may write objects of this bucket alone
  R2_SECRET_ACCESS_KEY=
  R2_BUCKET=              the name of the bucket
  R2_PUBLIC_URL=          the address the bucket is read at, as https://evidence.example.com

A variable of the environment with one of these names is used before the line of the file.
`

// timeout is how long one file may take to upload.
const timeout = 2 * time.Minute

// pictures are the kinds of file a comment can show, by extension, with the type each is served as.
var pictures = map[string]string{".png": "image/png", ".gif": "image/gif", ".webp": "image/webp", ".jpg": "image/jpeg"}

func main() {
	log.SetFlags(0)
	pr := flag.Int("pr", 0, "the number of the pull request the evidence is for")
	post := flag.Bool("post", false, "write the comment of the pull request, in place of printing it")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()
	if *pr <= 0 || flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	type run struct {
		name, dir, report string
	}
	var runs []run
	for _, dir := range flag.Args() {
		report, err := os.ReadFile(filepath.Join(dir, "report.md"))
		if err != nil {
			log.Fatalf("%v. Name a folder that dev/verify wrote, as build/evidence/<name>", err)
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			log.Fatal(err)
		}
		name := filepath.Base(abs)
		if !plain.MatchString(name) {
			log.Fatalf("the folder %q cannot be part of an address: name it with letters, digits, dots, dashes and underscores alone", name)
		}
		runs = append(runs, run{name: name, dir: dir, report: string(report)})
	}
	b, err := settings()
	if err != nil {
		log.Fatal(err)
	}
	home, _ := os.UserHomeDir()

	var names []string
	sections := map[string]string{}
	for _, r := range runs {
		prefix := fmt.Sprintf("pr-%d/%s", *pr, r.name)
		urls := map[string]string{}
		for _, p := range shown(r.report) {
			if !plain.MatchString(p.file) {
				log.Fatalf("the picture %q cannot be part of an address: name it in its shot step with letters, digits, dots, dashes and underscores alone", p.file)
			}
			data, err := os.ReadFile(filepath.Join(r.dir, p.file))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				log.Fatal(err)
			}
			// The name has the hash of the picture, as GitHub keeps the picture of an address it has shown once.
			sum := sha256.Sum256(data)
			ext := path.Ext(p.file)
			key := fmt.Sprintf("%s/%s-%s%s", prefix, strings.TrimSuffix(p.file, ext), hex.EncodeToString(sum[:4]), ext)
			if err := b.put(key, pictures[ext], data); err != nil {
				log.Fatal(err)
			}
			urls[p.file] = b.public + "/" + key
		}
		text := section(r.name, r.report, urls)
		// A failure or a panic of the run names files by their whole path, which says who ran it.
		if home != "" {
			text = strings.ReplaceAll(text, home, "~")
		}
		if err := b.put(prefix+"/report.md", "text/markdown; charset=utf-8", []byte(text)); err != nil {
			log.Fatal(err)
		}
		fmt.Fprintf(os.Stderr, "uploaded %d pictures and the report to %s/%s/\n", len(urls), b.public, prefix)
		names = append(names, r.name)
		sections[r.name] = text
	}
	if !*post {
		fmt.Print(merge("", names, sections))
		return
	}
	url, err := write(*pr, names, sections)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(url)
}

// link matches a link or a picture of Markdown whose target is a file beside the report: no folder and no scheme.
var link = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^()/:]+)\)`)

// plain matches a name that an address takes as it is, so that what is signed is what is sent.
var plain = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

type picture struct {
	file string
	// what says what to look at in the picture, and is empty where the step gave the picture a name alone.
	what string
}

// shown lists the pictures a report shows, each once, in the order they come.
func shown(report string) []picture {
	var all []picture
	seen := map[string]bool{}
	for _, m := range link.FindAllStringSubmatch(report, -1) {
		file := m[3]
		if ext := path.Ext(file); m[1] == "!" && pictures[ext] != "" && !seen[file] {
			seen[file] = true
			p := picture{file: file, what: m[2]}
			if p.what == strings.TrimSuffix(file, ext) {
				p.what = ""
			}
			all = append(all, p)
		}
	}
	return all
}

// section writes a run for a reader who decides from it whether the change works:
// whether it passed and what it was for, then the pictures with what to look at in each,
// and the steps folded away, for when a picture leaves a doubt.
// A link to a file beside the report would lead nowhere from a comment, so the steps name the file.
func section(name, report string, urls map[string]string) string {
	title, steps, failed := name, 0, false
	for line := range strings.Lines(report) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "- **FAILED**"), strings.HasPrefix(line, "- **PANIC**"):
			failed = true
		case strings.HasPrefix(line, "- `"):
			steps++
		case title == name && line != "" && !strings.ContainsAny(line[:1], "-!#`"):
			title = line
		}
	}
	var b strings.Builder
	mark := "✅ Passed"
	if failed {
		mark = "❌ Failed"
	}
	fmt.Fprintf(&b, "### %s: %s\n\n", mark, title)
	for _, p := range shown(report) {
		url, ok := urls[p.file]
		if !ok {
			continue
		}
		what := p.what
		if what == "" {
			what = "`" + strings.TrimSuffix(p.file, path.Ext(p.file)) + "`"
		}
		fmt.Fprintf(&b, "**%s**\n\n![%s](%s)\n\n", what, strings.TrimSuffix(p.file, path.Ext(p.file)), url)
	}
	body := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(report), "# Verification"))
	body = link.ReplaceAllString(body, "`$3`")
	fmt.Fprintf(&b, "<details>\n<summary>The %d steps of <code>%s</code></summary>\n\n%s\n\n</details>\n", steps, name, body)
	return b.String()
}

// marker is how the comment of a pull request that holds the evidence is found again.
const marker = "<!-- pixelrow-evidence -->"

// head matches the line before the section of a run, which names the run.
var head = regexp.MustCompile(`(?m)^<!-- evidence:([A-Za-z0-9._-]+) -->\n`)

// merge puts the sections of runs into the comment a pull request has, which is empty when it has none.
// A run that is in the comment already is replaced where it stands, so that a run done again leaves one section,
// and the runs of an earlier call stay.
func merge(old string, names []string, sections map[string]string) string {
	var order []string
	all := map[string]string{}
	at := head.FindAllStringSubmatchIndex(old, -1)
	for i, m := range at {
		end := len(old)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		name := old[m[2]:m[3]]
		order = append(order, name)
		all[name] = strings.TrimSpace(old[m[1]:end])
	}
	for _, name := range names {
		if _, ok := all[name]; !ok {
			order = append(order, name)
		}
		all[name] = strings.TrimSpace(sections[name])
	}
	var b strings.Builder
	b.WriteString(marker + "\n## Driven in the app\n\n")
	for _, name := range order {
		fmt.Fprintf(&b, "<!-- evidence:%s -->\n%s\n\n", name, all[name])
	}
	return b.String()
}

// limit is the longest comment GitHub takes, in characters.
const limit = 65536

// write puts the sections in the one comment of the pull request that holds its evidence, and returns its address.
func write(pr int, names []string, sections map[string]string) (string, error) {
	list := fmt.Sprintf("repos/{owner}/{repo}/issues/%d/comments", pr)
	found, err := gh(nil, "api", "--paginate", list, "--jq", fmt.Sprintf(`.[] | select(.body | startswith(%q)) | .id`, marker))
	if err != nil {
		return "", err
	}
	id, _, _ := strings.Cut(strings.TrimSpace(found), "\n")
	old := ""
	if id != "" {
		if old, err = gh(nil, "api", "repos/{owner}/{repo}/issues/comments/"+id, "--jq", ".body"); err != nil {
			return "", err
		}
	}
	body := merge(strings.ReplaceAll(old, "\r\n", "\n"), names, sections)
	if len([]rune(body)) > limit {
		return "", fmt.Errorf("the comment would have %d characters, and GitHub takes %d: post fewer runs, or runs of fewer steps", len([]rune(body)), limit)
	}
	if id == "" {
		return gh([]byte(body), "api", list, "-F", "body=@-", "--jq", ".html_url")
	}
	return gh([]byte(body), "api", "-X", "PATCH", "repos/{owner}/{repo}/issues/comments/"+id, "-F", "body=@-", "--jq", ".html_url")
}

// gh runs the program of GitHub with input on its standard input, and returns what it printed.
func gh(input []byte, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Stdin = bytes.NewReader(input)
	var errs bytes.Buffer
	cmd.Stderr = &errs
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("gh %s: %w: %s", args[0], err, strings.TrimSpace(errs.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

type bucket struct {
	account, key, secret, name string
	// public is the address the bucket is read at, without a slash at its end.
	public string
}

// names are the settings of a bucket, none of which has a default.
var names = []string{"R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_BUCKET", "R2_PUBLIC_URL"}

func settings() (bucket, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return bucket{}, err
	}
	// XDG_CONFIG_HOME is not read, as a dev run of the app sets it to a folder of the repository, where the keys must not be.
	file := filepath.Join(home, ".config", "pixelrow-dev", ".env")
	values := map[string]string{}
	info, err := os.Stat(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return bucket{}, err
	case info.Mode().Perm()&0o077 != 0:
		return bucket{}, fmt.Errorf("%s holds a key and others can read it: run chmod 600 on it", file)
	default:
		text, err := os.ReadFile(file)
		if err != nil {
			return bucket{}, err
		}
		values = parse(string(text))
	}
	var missing []string
	for _, name := range names {
		if v := os.Getenv(name); v != "" {
			values[name] = v
		}
		if values[name] == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return bucket{}, fmt.Errorf("%s is not set: write it as a line NAME=value of %s", strings.Join(missing, ", "), file)
	}
	public := strings.TrimRight(values["R2_PUBLIC_URL"], "/")
	if !strings.HasPrefix(public, "https://") {
		return bucket{}, errors.New("R2_PUBLIC_URL is not an address: write it as https://evidence.example.com")
	}
	return bucket{
		account: values["R2_ACCOUNT_ID"], key: values["R2_ACCESS_KEY_ID"], secret: values["R2_SECRET_ACCESS_KEY"],
		name: values["R2_BUCKET"], public: public,
	}, nil
}

// parse reads lines of NAME=value, where a value may be in quotes, and a line may start with export or be a comment.
func parse(text string) map[string]string {
	values := map[string]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		name, value, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		values[strings.TrimSpace(name)] = value
	}
	return values
}

// put writes an object of the bucket.
// Each part of key is made of letters, digits, dots, dashes and underscores, which an address takes as they are.
func (b bucket) put(key, kind string, data []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	url := fmt.Sprintf("https://%s.r2.cloudflarestorage.com/%s/%s", b.account, b.name, key)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", kind)
	// R2 has one region, which it names auto.
	sign(req, data, b.key, b.secret, "auto", time.Now())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("upload %s: %w", key, err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		answer, _ := io.ReadAll(io.LimitReader(res.Body, 1<<10))
		return fmt.Errorf("upload %s: the bucket answered %s: %s. Check the keys and the name of the bucket in the .env file", key, res.Status, strings.TrimSpace(string(answer)))
	}
	return nil
}
