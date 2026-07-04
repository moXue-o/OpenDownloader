package http

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"time"
)

type Config struct {
	Timeout        time.Duration
	ConnectTimeout time.Duration
	MaxRetries     int
	BufferSize     int
	UserAgent      string
	FollowRedirect bool
	TLSConfig      *tls.Config
}

var DefaultConfig = Config{
	Timeout:        5 * time.Minute,
	ConnectTimeout: 30 * time.Second,
	MaxRetries:     3,
	BufferSize:     32 * 1024,
	UserAgent:      "OpenDownloader/1.0",
	FollowRedirect: true,
	TLSConfig:      &tls.Config{MinVersion: tls.VersionTLS12},
}

type Client struct {
	config Config
	client *http.Client
}

func NewClient(cfg Config) *Client {
	if cfg.Timeout == 0 {
		cfg = DefaultConfig
	}

	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		TLSClientConfig:     cfg.TLSConfig,
		DialContext:         newDialer(cfg.ConnectTimeout),
		IdleConnTimeout:     90 * time.Second,
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 32,
		MaxConnsPerHost:     32,
		DisableKeepAlives:   false,
		DisableCompression:  true,
		ResponseHeaderTimeout: 30 * time.Second,
	}

	return &Client{
		config: cfg,
		client: &http.Client{
			Transport: transport,
			Timeout:   cfg.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if !cfg.FollowRedirect {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
	}
}

func (c *Client) Do(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", c.config.UserAgent)
	return c.client.Do(req)
}

func newDialer(timeout time.Duration) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		d := net.Dialer{
			Timeout: timeout,
		}
		return d.DialContext(ctx, network, addr)
	}
}