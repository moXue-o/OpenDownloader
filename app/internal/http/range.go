package http

import (
	"fmt"
	"strconv"
	"strings"
)

type RangeParser struct{}

func (rp *RangeParser) ParseRange(header string, size int64) ([]Range, error) {
	if header == "" {
		return nil, nil
	}

	if !strings.HasPrefix(header, "bytes=") {
		return nil, ErrInvalidRange
	}

	parts := strings.Split(header[6:], ",")
	var ranges []Range

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		idx := strings.Index(part, "-")
		if idx < 0 {
			return nil, ErrInvalidRange
		}

		startStr := strings.TrimSpace(part[:idx])
		endStr := strings.TrimSpace(part[idx+1:])

		var start, end int64
		var parseErr error

		if startStr == "" {
			end, parseErr = parseInt64(endStr)
			if parseErr != nil {
				return nil, ErrInvalidRange
			}
			start = size - end - 1
			end = size - 1
		} else if endStr == "" {
			start, parseErr = parseInt64(startStr)
			if parseErr != nil {
				return nil, ErrInvalidRange
			}
			end = size - 1
		} else {
			start, parseErr = parseInt64(startStr)
			if parseErr != nil {
				return nil, ErrInvalidRange
			}
			end, parseErr = parseInt64(endStr)
			if parseErr != nil {
				return nil, ErrInvalidRange
			}
		}

		if start > end || start < 0 || end >= size {
			return nil, ErrInvalidRange
		}

		ranges = append(ranges, Range{
			Start: start,
			End:   end,
		})
	}

	return ranges, nil
}

type Range struct {
	Start int64
	End   int64
}

func (r Range) ContentRange(size int64) string {
	return fmt.Sprintf("bytes %d-%d/%d", r.Start, r.End, size)
}

func (r Range) Length() int64 {
	return r.End - r.Start + 1
}

func parseInt64(s string) (int64, error) {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse int64 %q: %w", s, err)
	}
	return v, nil
}