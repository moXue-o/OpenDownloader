package utils

import (
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// IsValidURL 检查字符串是否为有效的 HTTP/HTTPS URL
func IsValidURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// FilenameFromURL 从 URL 路径中提取文件名
func FilenameFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	name := path.Base(u.Path)
	if name == "." || name == "/" || name == "" {
		return ""
	}

	return SafeFilename(name)
}

// FilenameFromHeader 从 HTTP 响应头 Content-Disposition 中提取文件名
func FilenameFromHeader(header http.Header) string {
	disposition := header.Get("Content-Disposition")
	if disposition == "" {
		return ""
	}

	_, params, err := mime.ParseMediaType(disposition)
	if err == nil {
		if filename := params["filename"]; filename != "" {
			return SafeFilename(filename)
		}
		if filename := params["filename*"]; filename != "" {
			return decodeRFC5987(filename)
		}
	}

	parts := strings.Split(disposition, ";")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(strings.ToLower(part), "filename=") {
			filename := strings.TrimPrefix(part, "filename=")
			filename = strings.Trim(filename, `"`)
			return SafeFilename(filename)
		}
	}

	return ""
}

// ContentTypeToExtension 根据 Content-Type 返回常见文件扩展名
func ContentTypeToExtension(contentType string) string {
	ext, err := mime.ExtensionsByType(contentType)
	if err == nil && len(ext) > 0 {
		return ext[0]
	}

	switch {
	case strings.Contains(contentType, "application/zip"):
		return ".zip"
	case strings.Contains(contentType, "application/x-rar-compressed"):
		return ".rar"
	case strings.Contains(contentType, "application/pdf"):
		return ".pdf"
	case strings.Contains(contentType, "image/jpeg"):
		return ".jpg"
	case strings.Contains(contentType, "image/png"):
		return ".png"
	case strings.Contains(contentType, "video/mp4"):
		return ".mp4"
	default:
		return ""
	}
}

// decodeRFC5987 解码 RFC5987 编码的 filename* 值
func decodeRFC5987(value string) string {
	parts := strings.SplitN(value, "'", 3)
	if len(parts) != 3 {
		return SafeFilename(value)
	}

	encoded := parts[2]
	decoded, err := url.PathUnescape(encoded)
	if err != nil {
		return SafeFilename(encoded)
	}

	return SafeFilename(decoded)
}
