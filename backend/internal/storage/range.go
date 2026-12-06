package storage

import (
	"context"
	"io"
	"strconv"
	"strings"
)

// ObjectRange 描述一次按字节区间读取的结果。
type ObjectRange struct {
	Start int64
	End   int64
	Total int64
	// Partial 表示存储端接受了 Range 请求并返回了部分内容（Content-Range 存在）。
	// 为 false 时说明 Range 未被接受（如对象不支持或区间无效），应回退全文输出。
	Partial bool
}

// RangeDownloader 是可选存储引擎接口：支持按 HTTP Range 读取对象。
// 实现它的引擎（如 OSS）能让 /media/ 与 /api/v1/media/ 对视频/大文件
// 返回 206 Partial Content，浏览器才能正常 seek、拖动进度条并按需缓冲。
type RangeDownloader interface {
	DownloadRange(ctx context.Context, objectKey, rangeHeader string) (io.ReadCloser, ObjectRange, error)
}

// ObjectStat 是可选存储引擎接口：返回对象总大小（字节）。
// 普通全量下载路径据此设置 Content-Length，避免响应变成 chunked——
// CDN 缓存 chunked 全文后无法按 Range 切片，会导致
// 视频/大文件在缓存命中时只能拿到 200 全文而无法 206。
type ObjectStat interface {
	Stat(ctx context.Context, objectKey string) (int64, error)
}

// ParseContentRange 解析 "bytes start-end/total" 形式的 Content-Range 响应头。
func ParseContentRange(value string) (ObjectRange, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "bytes ") {
		return ObjectRange{}, false
	}
	rest := strings.TrimPrefix(value, "bytes ")
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 {
		return ObjectRange{}, false
	}
	startEnd := strings.SplitN(parts[0], "-", 2)
	if len(startEnd) != 2 {
		return ObjectRange{}, false
	}
	start, err1 := strconv.ParseInt(strings.TrimSpace(startEnd[0]), 10, 64)
	end, err2 := strconv.ParseInt(strings.TrimSpace(startEnd[1]), 10, 64)
	if err1 != nil || err2 != nil {
		return ObjectRange{}, false
	}
	total, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err != nil {
		return ObjectRange{}, false
	}
	return ObjectRange{Start: start, End: end, Total: total, Partial: true}, true
}
