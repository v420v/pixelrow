package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"
)

// sign adds to a request the headers by which a store that speaks the protocol of S3 knows who sent it,
// with version 4 of the signatures of AWS.
// It signs every header the request has then, so a header set after it is not covered.
// The path of the request needs no escaping, and it has no query.
func sign(req *http.Request, body []byte, key, secret, region string, at time.Time) {
	sum := sha256.Sum256(body)
	day, stamp := at.UTC().Format("20060102"), at.UTC().Format("20060102T150405Z")
	req.Header.Set("X-Amz-Content-Sha256", hex.EncodeToString(sum[:]))
	req.Header.Set("X-Amz-Date", stamp)

	headers := map[string]string{"host": req.URL.Host}
	for name, values := range req.Header {
		headers[strings.ToLower(name)] = strings.TrimSpace(strings.Join(values, ","))
	}
	signed := make([]string, 0, len(headers))
	for name := range headers {
		signed = append(signed, name)
	}
	slices.Sort(signed)
	var canonical strings.Builder
	canonical.WriteString(req.Method + "\n" + req.URL.Path + "\n\n")
	for _, name := range signed {
		canonical.WriteString(name + ":" + headers[name] + "\n")
	}
	canonical.WriteString("\n" + strings.Join(signed, ";") + "\n" + hex.EncodeToString(sum[:]))

	scope := day + "/" + region + "/s3/aws4_request"
	request := sha256.Sum256([]byte(canonical.String()))
	text := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(request[:])
	mac := []byte("AWS4" + secret)
	for _, part := range []string{day, region, "s3", "aws4_request", text} {
		mac = hmacOf(mac, part)
	}
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+key+"/"+scope+", SignedHeaders="+strings.Join(signed, ";")+", Signature="+hex.EncodeToString(mac))
}

func hmacOf(key []byte, text string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(text))
	return h.Sum(nil)
}
