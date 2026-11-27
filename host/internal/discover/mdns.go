package discover

import (
	"os"

	"github.com/grandcat/zeroconf"
)

type Service struct {
	s *zeroconf.Server
}

func Publish(instance string, port int) (*Service, error) {
	if instance == "" {
		h, err := os.Hostname()
		if err != nil {
			instance = "ryadom"
		} else {
			instance = h
		}
	}
	srv, err := zeroconf.Register(instance, "_ryadom._tcp", "local.", port, []string{"vn=1"}, nil)
	if err != nil {
		return nil, err
	}
	return &Service{s: srv}, nil
}

func (s *Service) Shutdown() {
	if s != nil && s.s != nil {
		s.s.Shutdown()
	}
}

func Hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "ryadom"
	}
	return h
}
