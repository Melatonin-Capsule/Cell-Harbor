package api

import (
	"crypto/tls"
	_ "embed"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/1239t/vohive/internal/db"
	"github.com/1239t/vohive/internal/groundwire"
	"github.com/1239t/vohive/pkg/logger"
	"github.com/gin-gonic/gin"
)

//go:embed groundwire_setup.html
var groundwireSetupHTML string

func (s *Server) handleMarkSMSRead(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var request struct {
		IDs []uint `json:"ids"`
	}
	if c.ShouldBindJSON(&request) != nil || len(request.IDs) == 0 || len(request.IDs) > 200 {
		c.JSON(400, gin.H{"message": "请指定 1–200 条短信"})
		return
	}
	if err := db.MarkSMSRead(request.IDs); err != nil {
		c.JSON(503, gin.H{"message": "更新已读状态失败"})
		return
	}
	c.JSON(200, gin.H{"status": "ok"})
}

func (s *Server) initGroundwire() error {
	path := os.Getenv("CELLHARBOR_GROUNDWIRE_CONFIG")
	if path == "" {
		path = os.Getenv("VOHIVE_GROUNDWIRE_CONFIG")
	}
	if path == "" {
		return nil
	}
	config, err := groundwire.Load(path)
	if err != nil {
		return err
	}
	s.groundwire, err = groundwire.New(config, db.DB, func(a groundwire.Account) (func(string, string) error, error) {
		if s.pool == nil {
			return nil, errors.New("device pool unavailable")
		}
		w := s.pool.GetWorker(a.DeviceID)
		if w == nil || strings.TrimSpace(w.GetIMSI()) != a.IMSI {
			return nil, errors.New("bound SIM unavailable")
		}
		// IMS runtimes own their history and asynchronous delivery IDs. Do not
		// silently route an AT-bound account through IMS and duplicate records.
		if s.pool.IsVoWiFiActive(w.ID) {
			return nil, errors.New("AT SMS account cannot use IMS mode")
		}
		return func(phone, body string) error {
			if strings.TrimSpace(w.GetIMSI()) != a.IMSI {
				return errors.New("SIM changed")
			}
			return w.SendSMS(phone, body)
		}, nil
	})
	return err
}

func (s *Server) registerGroundwirePublic(r *gin.Engine) {
	for _, path := range []string{"/api/groundwire/send", "/api/groundwire/fetch"} {
		r.Any(path, func(c *gin.Context) {
			if s.groundwire == nil {
				c.JSON(503, gin.H{"message": "Groundwire 短信尚未配置"})
				return
			}
			s.groundwire.ServeHTTP(c.Writer, c.Request)
		})
	}
	// The standalone setup page is intentionally closed. Groundwire settings
	// are available only inside the authenticated Dashboard.
	r.GET("/groundwire-setup", func(c *gin.Context) {
		c.JSON(http.StatusGone, gin.H{"message": "独立 Groundwire 配置页已关闭，请在 Dashboard 的网络与证书页面配置"})
	})
}
func (s *Server) handleGroundwireSetup(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if c.Request.TLS == nil {
		c.JSON(426, gin.H{"message": "请通过 HTTPS 查看配置"})
		return
	}
	if s.groundwire == nil {
		c.JSON(503, gin.H{"message": "Groundwire 短信尚未配置"})
		return
	}
	c.JSON(200, gin.H{"accounts": s.groundwire.Setup()})
}

// Existing HTTP UI stays on its original port. The HTTPS listener also serves
// the UI so that administrators can securely copy SMS connection settings.
func (s *Server) startGroundwireTLS(handler http.Handler, main *http.Server) error {
	if s.groundwire == nil {
		return nil
	}
	addr := os.Getenv("CELLHARBOR_GROUNDWIRE_TLS_ADDR")
	cert := os.Getenv("CELLHARBOR_GROUNDWIRE_TLS_CERT")
	key := os.Getenv("CELLHARBOR_GROUNDWIRE_TLS_KEY")
	if addr == "" {
		addr = os.Getenv("VOHIVE_GROUNDWIRE_TLS_ADDR")
	}
	if cert == "" {
		cert = os.Getenv("VOHIVE_GROUNDWIRE_TLS_CERT")
	}
	if key == "" {
		key = os.Getenv("VOHIVE_GROUNDWIRE_TLS_KEY")
	}
	if addr == "" || cert == "" || key == "" {
		return errors.New("Groundwire requires TLS address, certificate and key")
	}
	if _, err := tls.LoadX509KeyPair(cert, key); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			// Read renewed certificate files without a service restart.
			pair, err := tls.LoadX509KeyPair(cert, key)
			return &pair, err
		}},
	}
	s.httpSrvMu.Lock()
	s.groundwireTLS = srv
	s.httpSrvMu.Unlock()
	go func() {
		if err := srv.Serve(tls.NewListener(listener, srv.TLSConfig)); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("Groundwire HTTPS 服务退出", "err", err)
			_ = main.Close()
		}
	}()
	return nil
}
