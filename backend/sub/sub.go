package sub

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/middleware"
	"github.com/Hhz0823/1s-ui/network"
	"github.com/Hhz0823/1s-ui/service"

	"github.com/gin-gonic/gin"
)

type Server struct {
	service.SettingService
	mu                     sync.Mutex
	ctx                    context.Context
	cancel                 context.CancelFunc
	done                   chan error
	retryInitial, retryMax time.Duration
}

func NewServer() *Server {
	return &Server{ctx: context.Background(), retryInitial: 3 * time.Second, retryMax: 30 * time.Second}
}

func (s *Server) initRouter() (*gin.Engine, error) {
	// The web server sets Gin's process-wide mode and log writers at startup.
	// Retrying a subscription listener must not mutate them while serving traffic.
	engine := gin.Default()
	engine.Use(service.GuardHTTP)

	subPath, err := s.SettingService.GetSubPath()
	if err != nil {
		return nil, err
	}

	subDomain, err := s.SettingService.GetSubDomain()
	if err != nil {
		return nil, err
	}

	if subDomain != "" {
		engine.Use(middleware.DomainValidator(subDomain))
	}

	g := engine.Group(subPath)
	NewSubHandler(g)

	return engine, nil
}

func (s *Server) buildAndListen() (*http.Server, net.Listener, service.SubServerStatus, error) {
	status := service.SubServerStatus{
		LastAttempt: time.Now().Unix(),
	}

	engine, err := s.initRouter()
	if err != nil {
		return nil, nil, status, err
	}

	certFile, err := s.SettingService.GetSubCertFile()
	if err != nil {
		return nil, nil, status, err
	}
	keyFile, err := s.SettingService.GetSubKeyFile()
	if err != nil {
		return nil, nil, status, err
	}
	listen, err := s.SettingService.GetSubListen()
	if err != nil {
		return nil, nil, status, err
	}
	port, err := s.SettingService.GetSubPort()
	if err != nil {
		return nil, nil, status, err
	}

	listen = strings.TrimSpace(listen)
	if host := strings.Trim(listen, "[]"); net.ParseIP(host) != nil {
		listen = host
	}
	certFile = strings.TrimSpace(certFile)
	keyFile = strings.TrimSpace(keyFile)

	status.Listen = listen
	status.Port = port
	status.TLS = certFile != "" || keyFile != ""

	if port < 1 || port > 65535 {
		err = fmt.Errorf("subscription port must be between 1 and 65535")
		return nil, nil, status, err
	}

	var tlsConfig *tls.Config
	if status.TLS {
		if certFile == "" || keyFile == "" {
			err = fmt.Errorf("subscription TLS requires both subCertFile and subKeyFile")
			return nil, nil, status, err
		}
		cert, loadErr := tls.LoadX509KeyPair(certFile, keyFile)
		if loadErr != nil {
			return nil, nil, status, loadErr
		}
		tlsConfig = &tls.Config{
			Certificates: []tls.Certificate{cert},
		}
	}

	listenAddr := net.JoinHostPort(listen, strconv.Itoa(port))
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return nil, nil, status, err
	}

	if tlsConfig != nil {
		listener = network.NewAutoHttpsListener(listener)
		listener = tls.NewListener(listener, tlsConfig)
	}

	httpServer := &http.Server{
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	status.Running = true
	status.Address = listener.Addr().String()
	return httpServer, listener, status, nil
}

// Return the first bind result synchronously. A failed listener retries
// independently, so a cold start can still bring up the administration UI.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil {
		return errors.New("subscription server already started")
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.done = make(chan error, 1)
	ready := make(chan error, 1)
	go s.serve(s.ctx, ready)
	return <-ready
}

func (s *Server) serve(ctx context.Context, ready chan<- error) {
	delay := s.retryInitial
	for attempt := 1; ; attempt++ {
		srv, ln, st, err := s.buildAndListen()
		st.Attempts = attempt
		if err == nil {
			delay = s.retryInitial
			service.SetSubServerStatus(st)
			logger.Info("Subscription server listening on ", st.Address)
			stopped := make(chan error, 1)
			go func() { stopped <- srv.Serve(ln) }()
			if attempt == 1 {
				ready <- nil
			}
			select {
			case <-ctx.Done():
				closing, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				err = srv.Shutdown(closing)
				cancel()
				if err != nil {
					_ = srv.Close()
				}
				<-stopped
				s.done <- err
				return
			case err = <-stopped:
				_ = srv.Close()
			}
		}
		st.Running = false
		st.Retrying = true
		st.LastError = err.Error()
		st.NextRetry = time.Now().Add(delay).Unix()
		service.SetSubServerStatus(st)
		if attempt == 1 {
			ready <- err
		} else if delay == s.retryInitial {
			logger.Warning("subscription server: ", err)
		}
		select {
		case <-ctx.Done():
			s.done <- nil
			return
		case <-time.After(delay):
			delay = min(2*delay, s.retryMax)
		}
	}
}

func (s *Server) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done == nil {
		return nil
	}
	s.cancel()
	err := <-s.done
	s.done = nil
	service.SetSubServerStatus(service.SubServerStatus{})
	return err
}

func (s *Server) GetCtx() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}
