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
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const usage = `evidence uploads the pictures and the report of a run of dev/verify, and prints a comment for a pull request.

  go run ./dev/evidence -pr 215 build/evidence/duplicate-rows | gh pr comment 215 --body-file -

It uploads report.md and the pictures the report shows, and nothing else: no export, no dump, no database
and no connections.toml, whose links in the comment become plain names.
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
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()
	if *pr <= 0 || flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	dir := flag.Arg(0)
	report, err := os.ReadFile(filepath.Join(dir, "report.md"))
	if err != nil {
		log.Fatalf("%v. Name a folder that dev/verify wrote, as build/evidence/<name>", err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		log.Fatal(err)
	}
	if !plain.MatchString(filepath.Base(abs)) {
		log.Fatalf("the folder %q cannot be part of an address: name it with letters, digits, dots, dashes and underscores alone", filepath.Base(abs))
	}
	b, err := settings()
	if err != nil {
		log.Fatal(err)
	}
	prefix := fmt.Sprintf("pr-%d/%s", *pr, filepath.Base(abs))

	urls := map[string]string{}
	for _, name := range shown(string(report)) {
		if !plain.MatchString(name) {
			log.Fatalf("the picture %q cannot be part of an address: name it in its shot step with letters, digits, dots, dashes and underscores alone", name)
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			log.Fatal(err)
		}
		// The name has the hash of the picture, as GitHub keeps the picture of an address it has shown once.
		sum := sha256.Sum256(data)
		ext := path.Ext(name)
		key := fmt.Sprintf("%s/%s-%s%s", prefix, strings.TrimSuffix(name, ext), hex.EncodeToString(sum[:4]), ext)
		if err := b.put(key, pictures[ext], data); err != nil {
			log.Fatal(err)
		}
		urls[name] = b.public + "/" + key
	}
	comment := rewrite(string(report), urls)
	// A failure or a panic of the run names files by their whole path, which says who ran it.
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		comment = strings.ReplaceAll(comment, home, "~")
	}
	if err := b.put(prefix+"/report.md", "text/markdown; charset=utf-8", []byte(comment)); err != nil {
		log.Fatal(err)
	}
	fmt.Print(comment)
	fmt.Fprintf(os.Stderr, "uploaded %d pictures and the report to %s/%s/\n", len(urls), b.public, prefix)
}

// link matches a link or a picture of Markdown whose target is a file beside the report: no folder and no scheme.
var link = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^()/:]+)\)`)

// plain matches a name that an address takes as it is, so that what is signed is what is sent.
var plain = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// shown lists the pictures a report shows, each once, in the order they come.
func shown(report string) []string {
	var names []string
	seen := map[string]bool{}
	for _, m := range link.FindAllStringSubmatch(report, -1) {
		if name := m[3]; m[1] == "!" && pictures[path.Ext(name)] != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

// rewrite gives each picture of a report the address it was uploaded to.
// A link to a file that was not uploaded would lead nowhere from a comment, so it becomes the name of the file.
func rewrite(report string, urls map[string]string) string {
	return link.ReplaceAllStringFunc(report, func(s string) string {
		m := link.FindStringSubmatch(s)
		if url, ok := urls[m[3]]; ok {
			return fmt.Sprintf("%s[%s](%s)", m[1], m[2], url)
		}
		return "`" + m[3] + "`"
	})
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
