package archive

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var bucketPattern = regexp.MustCompile(
	`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`,
)

type R2Storage struct {
	endpoint  string
	bucket    string
	accessKey string
	secretKey string
	client    *http.Client
}

func NewR2Storage(
	endpoint string,
	bucket string,
	accessKey string,
	secretKey string,
) (*R2Storage, error) {
	endpoint = strings.TrimRight(
		strings.TrimSpace(endpoint),
		"/",
	)

	u, err := url.Parse(endpoint)

	if err != nil ||
		u.Scheme != "https" ||
		u.Host == "" ||
		u.User != nil ||
		u.Path != "" ||
		u.RawQuery != "" ||
		u.Fragment != "" {
		return nil, errors.New("archive: invalid HTTPS R2 endpoint")
	}

	if !bucketPattern.MatchString(bucket) {
		return nil, errors.New("archive: invalid R2 bucket")
	}

	if accessKey == "" || secretKey == "" {
		return nil, errors.New("archive: incomplete R2 credentials")
	}

	return &R2Storage{
		endpoint:  endpoint,
		bucket:    bucket,
		accessKey: accessKey,
		secretKey: secretKey,
		client: &http.Client{
			Timeout: 45 * time.Second,
			CheckRedirect: func(
				req *http.Request,
				via []*http.Request,
			) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func (s *R2Storage) sign(
	req *http.Request,
	payloadHash string,
	now time.Time,
) {
	const region = "auto"
	const service = "s3"

	now = now.UTC()

	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")

	scope := date + "/" + region + "/" + service + "/aws4_request"

	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalHeaders := "host:" + req.URL.Host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"

	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+s.secretKey), date)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	kSigning := hmacSHA256(kService, "aws4_request")

	signature := hex.EncodeToString(
		hmacSHA256(kSigning, stringToSign),
	)

	authorization := "AWS4-HMAC-SHA256 Credential=" +
		s.accessKey + "/" + scope +
		", SignedHeaders=" + signedHeaders +
		", Signature=" + signature

	req.Header.Set("Authorization", authorization)
}

func (s *R2Storage) Put(
	ctx context.Context,
	key string,
	data []byte,
) error {
	if !validObjectKey(key) {
		return errors.New("archive: invalid object key")
	}

	// 内部生成的 key 只包含日期、十六进制字符及安全分隔符。
	target := s.endpoint + "/" + s.bucket + "/" + key

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPut,
		target,
		bytes.NewReader(data),
	)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/gzip")

	s.sign(req, sha256Hex(data), time.Now())

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("archive: R2 PUT HTTP %d", resp.StatusCode)
	}

	return nil
}
