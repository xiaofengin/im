// Package storage 提供 S3 兼容对象存储客户端（纯标准库 AWS SigV4）与上传会话逻辑。
package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

// S3 是轻量 S3 客户端：支持服务端 Header 签名调用与客户端预签名 URL（Query 签名）。
type S3 struct {
	endpoint   *url.URL
	publicBase *url.URL
	accessKey  string
	secretKey  string
	bucket     string
	region     string
	presignTTL time.Duration
	client     *http.Client
	now        func() time.Time
}

// NewS3 从配置构造 S3 客户端。
func NewS3(cfg config.UploadConfig, client *http.Client) (*S3, error) {
	ep, err := url.Parse(cfg.Endpoint)
	if err != nil || ep.Host == "" {
		return nil, errors.New("storage: S3 endpoint 非法")
	}
	pub := ep
	if cfg.PublicEndpoint != "" {
		p, pErr := url.Parse(cfg.PublicEndpoint)
		if pErr != nil || p.Host == "" {
			return nil, errors.New("storage: S3 public_endpoint 非法")
		}
		pub = p
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	ttl := cfg.PresignTTL.Std()
	if ttl <= 0 {
		ttl = time.Hour
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	return &S3{
		endpoint: ep, publicBase: pub,
		accessKey: cfg.AccessKey, secretKey: cfg.SecretKey,
		bucket: cfg.Bucket, region: region, presignTTL: ttl, client: client, now: time.Now,
	}, nil
}

// Error 是 S3 XML 错误响应。
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("storage: S3 错误 %d (%s): %s", e.Status, e.Code, e.Message)
}

// EnsureBucket 创建 bucket（已存在且归属本账号则视为成功）。
func (s *S3) EnsureBucket(ctx context.Context) error {
	_, _, err := s.doHeader(ctx, http.MethodPut, "", nil, nil, "")
	var se *Error
	if errors.As(err, &se) && se.Status == http.StatusConflict &&
		(se.Code == "BucketAlreadyOwnedByYou" || se.Code == "BucketAlreadyExists") {
		return nil
	}
	return err
}

// PresignPut 生成单文件直传 PUT 预签名 URL。
func (s *S3) PresignPut(key string, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = s.presignTTL
	}
	return s.presign(http.MethodPut, key, nil, ttl)
}

// PresignPart 生成某个分片的上传 PUT 预签名 URL。
func (s *S3) PresignPart(key, uploadID string, partNumber int, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = s.presignTTL
	}
	q := url.Values{}
	q.Set("partNumber", fmt.Sprintf("%d", partNumber))
	q.Set("uploadId", uploadID)
	return s.presign(http.MethodPut, key, q, ttl)
}

// PresignGet 生成对象下载 GET 预签名 URL。
func (s *S3) PresignGet(key string, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = s.presignTTL
	}
	return s.presign(http.MethodGet, key, nil, ttl)
}

// PartInfo 是分片信息。
type PartInfo struct {
	PartNumber int    `json:"part_number"`
	ETag       string `json:"etag"`
	Size       int64  `json:"size"`
}

// CreateMultipart 初始化 S3 分片上传，返回 S3 uploadId。
func (s *S3) CreateMultipart(ctx context.Context, key, mime string) (string, error) {
	q := url.Values{}
	q["uploads"] = []string{""}
	ct := mime
	if ct == "" {
		ct = "application/octet-stream"
	}
	body, _, err := s.doHeader(ctx, http.MethodPost, key, q, nil, ct)
	if err != nil {
		return "", err
	}
	var res struct {
		UploadID string `xml:"UploadId"`
	}
	if err := xml.Unmarshal(body, &res); err != nil || res.UploadID == "" {
		return "", fmt.Errorf("storage: 解析 InitiateMultipartUpload 响应失败: %w (%s)", err, string(body[:min(len(body), 256)]))
	}
	return res.UploadID, nil
}

// ListParts 拉取 S3 已上传的分片列表（自动分页），用于断点续传与 Complete。
func (s *S3) ListParts(ctx context.Context, key, uploadID string) ([]PartInfo, error) {
	var out []PartInfo
	marker := ""
	for {
		q := url.Values{}
		q.Set("uploadId", uploadID)
		if marker != "" {
			q.Set("part-number-marker", marker)
		}
		body, _, err := s.doHeader(ctx, http.MethodGet, key, q, nil, "")
		if err != nil {
			return nil, err
		}
		var res struct {
			IsTruncated   bool `xml:"IsTruncated"`
			NextMarkerInt int  `xml:"NextPartNumberMarker"`
			Parts         []struct {
				PartNumber int    `xml:"PartNumber"`
				ETag       string `xml:"ETag"`
				Size       int64  `xml:"Size"`
			} `xml:"Part"`
		}
		if err := xml.Unmarshal(body, &res); err != nil {
			return nil, fmt.Errorf("storage: 解析 ListParts 响应失败: %w", err)
		}
		for _, p := range res.Parts {
			out = append(out, PartInfo{PartNumber: p.PartNumber, ETag: p.ETag, Size: p.Size})
		}
		if !res.IsTruncated {
			return out, nil
		}
		marker = fmt.Sprintf("%d", res.NextMarkerInt)
	}
}

type multipartPartXML struct {
	PartNumber int    `xml:"PartNumber"`
	ETag       string `xml:"ETag"`
}

// CompleteMultipart 完成 S3 分片上传；parts 为空时自动查询 ListParts。
func (s *S3) CompleteMultipart(ctx context.Context, key, uploadID string, parts []PartInfo) (string, error) {
	if len(parts) == 0 {
		listed, err := s.ListParts(ctx, key, uploadID)
		if err != nil {
			return "", err
		}
		parts = listed
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].PartNumber < parts[j].PartNumber })
	var buf bytes.Buffer
	buf.WriteString("<CompleteMultipartUpload>")
	for _, p := range parts {
		buf.WriteString("<Part><PartNumber>")
		_, _ = fmt.Fprintf(&buf, "%d", p.PartNumber)
		buf.WriteString("</PartNumber><ETag>")
		_ = xml.EscapeText(&buf, []byte(p.ETag))
		buf.WriteString("</ETag></Part>")
	}
	buf.WriteString("</CompleteMultipartUpload>")

	q := url.Values{}
	q.Set("uploadId", uploadID)
	body, _, err := s.doHeader(ctx, http.MethodPost, key, q, buf.Bytes(), "application/xml")
	if err != nil {
		return "", err
	}
	// S3 CompleteMultipartUpload 即使失败也可能返回 HTTP 200 + <Error>，需检查根元素。
	var check struct {
		XMLName xml.Name
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
		ETag    string `xml:"ETag"`
	}
	if err := xml.Unmarshal(body, &check); err != nil {
		return "", fmt.Errorf("storage: 解析 CompleteMultipartUpload 响应失败: %w", err)
	}
	if check.XMLName.Local == "Error" {
		return "", fmt.Errorf("storage: S3 合并分片失败: %s %s", check.Code, check.Message)
	}
	return check.ETag, nil
}

// AbortMultipart 中止分片上传并释放已上传分片。
func (s *S3) AbortMultipart(ctx context.Context, key, uploadID string) error {
	q := url.Values{}
	q.Set("uploadId", uploadID)
	_, _, err := s.doHeader(ctx, http.MethodDelete, key, q, nil, "")
	return err
}

// PutObject 服务端直传对象（用于缩略图写入）。
func (s *S3) PutObject(ctx context.Context, key, contentType string, data []byte) error {
	_, _, err := s.doHeader(ctx, http.MethodPut, key, nil, data, contentType)
	return err
}

// GetObject 下载对象内容（maxBytes 限制读取上限，0 表示 32MiB）。
func (s *S3) GetObject(ctx context.Context, key string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = 32 << 20
	}
	data, _, err := s.doHeaderLimit(ctx, http.MethodGet, key, nil, nil, "", maxBytes+1)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("storage: 对象超过读取上限 %d 字节", maxBytes)
	}
	return data, nil
}

// PutBucketLifecycle 设置 uploads/ 前缀对象的自动过期天数（P10-5 数据保留对齐）。
// PutBucketLifecycle 为原始附件（uploads/）与缩略图（thumbs/）设置自动过期生命周期规则（P10-5）。
func (s *S3) PutBucketLifecycle(ctx context.Context, days int) error {
	if days <= 0 {
		return errors.New("storage: 生命周期天数必须大于 0")
	}
	xmlBody := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><LifecycleConfiguration>`+
		`<Rule><ID>im-retention-uploads</ID><Status>Enabled</Status><Filter><Prefix>uploads/</Prefix></Filter><Expiration><Days>%d</Days></Expiration></Rule>`+
		`<Rule><ID>im-retention-thumbs</ID><Status>Enabled</Status><Filter><Prefix>thumbs/</Prefix></Filter><Expiration><Days>%d</Days></Expiration></Rule>`+
		`</LifecycleConfiguration>`, days, days)
	q := url.Values{}
	q["lifecycle"] = []string{""}
	_, _, err := s.doHeader(ctx, http.MethodPut, "", q, []byte(xmlBody), "application/xml")
	return err
}

// GetBucketLifecycle 读取 bucket 当前生命周期配置 XML（未配置时 S3 返回 404 错误）。
func (s *S3) GetBucketLifecycle(ctx context.Context) ([]byte, error) {
	q := url.Values{}
	q["lifecycle"] = []string{""}
	body, _, err := s.doHeader(ctx, http.MethodGet, "", q, nil, "")
	return body, err
}

// DeleteBucketLifecycle 清除 bucket 生命周期规则（供测试恢复与运维回退使用）。
func (s *S3) DeleteBucketLifecycle(ctx context.Context) error {
	q := url.Values{}
	q["lifecycle"] = []string{""}
	_, _, err := s.doHeader(ctx, http.MethodDelete, "", q, nil, "")
	return err
}

func (s *S3) doHeader(ctx context.Context, method, key string, query url.Values, body []byte, contentType string) ([]byte, http.Header, error) {
	return s.doHeaderLimit(ctx, method, key, query, body, contentType, 16<<20)
}

func (s *S3) doHeaderLimit(ctx context.Context, method, key string, query url.Values, body []byte, contentType string, limit int64) ([]byte, http.Header, error) {
	u := s.objectURL(s.endpoint, key, query)
	payloadHash := sha256Hex(body)
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if contentType == "application/xml" {
		sum := md5.Sum(body)
		req.Header.Set("Content-MD5", base64.StdEncoding.EncodeToString(sum[:]))
	}

	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonHeaders := "host:" + u.Host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"
	canonReq := strings.Join([]string{
		method, encodePath(u.Path), canonicalQuery(query), canonHeaders, signedHeaders, payloadHash,
	}, "\n")
	scope := dateStamp + "/" + s.region + "/s3/aws4_request"
	sts := strings.Join([]string{
		"AWS4-HMAC-SHA256", amzDate, scope, sha256Hex([]byte(canonReq)),
	}, "\n")
	sig := hex.EncodeToString(hmacSHA256(s.signingKey(dateStamp), []byte(sts)))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKey, scope, signedHeaders, sig))

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var xe struct {
			Code    string `xml:"Code"`
			Message string `xml:"Message"`
		}
		_ = xml.Unmarshal(data, &xe)
		return data, resp.Header, &Error{Status: resp.StatusCode, Code: xe.Code, Message: xe.Message}
	}
	return data, resp.Header, nil
}

func (s *S3) presign(method, key string, extraQuery url.Values, ttl time.Duration) string {
	u := s.objectURL(s.publicBase, key, extraQuery)
	q := u.Query()
	now := s.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := dateStamp + "/" + s.region + "/s3/aws4_request"

	q.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	q.Set("X-Amz-Credential", s.accessKey+"/"+scope)
	q.Set("X-Amz-Date", amzDate)
	q.Set("X-Amz-Expires", fmt.Sprintf("%d", int64(ttl/time.Second)))
	q.Set("X-Amz-SignedHeaders", "host")

	canonHeaders := "host:" + u.Host + "\n"
	canonReq := strings.Join([]string{
		method, encodePath(u.Path), canonicalQuery(q), canonHeaders, "host", "UNSIGNED-PAYLOAD",
	}, "\n")
	sts := strings.Join([]string{
		"AWS4-HMAC-SHA256", amzDate, scope, sha256Hex([]byte(canonReq)),
	}, "\n")
	sig := hex.EncodeToString(hmacSHA256(s.signingKey(dateStamp), []byte(sts)))
	q.Set("X-Amz-Signature", sig)
	u.RawQuery = encodeCanonicalQuery(q)
	return u.String()
}

func (s *S3) objectURL(base *url.URL, key string, query url.Values) *url.URL {
	u := *base
	path := "/" + s.bucket
	if key != "" {
		path += "/" + key
	}
	if u.Path != "" && u.Path != "/" {
		path = strings.TrimRight(u.Path, "/") + path
	}
	u.Path = path
	u.RawPath = encodePath(path)
	if query != nil {
		u.RawQuery = query.Encode()
	}
	return &u
}

func (s *S3) signingKey(dateStamp string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+s.secretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(s.region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	return hmacSHA256(kService, []byte("aws4_request"))
}

func encodePath(rawPath string) string {
	if rawPath == "" {
		return "/"
	}
	parts := strings.Split(rawPath, "/")
	for i, p := range parts {
		parts[i] = awsEscape(p)
	}
	return strings.Join(parts, "/")
}

func awsEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func canonicalQuery(q url.Values) string { return encodeCanonicalQuery(q) }

func encodeCanonicalQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var pairs []string
	for _, k := range keys {
		vals := append([]string(nil), q[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			pairs = append(pairs, awsEscape(k)+"="+awsEscape(v))
		}
	}
	return strings.Join(pairs, "&")
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	_, _ = m.Write(data)
	return m.Sum(nil)
}
