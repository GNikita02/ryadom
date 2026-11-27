package pairs

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Pair struct {
	Name   string `json:"name"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	HostID string `json:"host_id"`
	Key    string `json:"key"`
}

type fileDoc struct {
	Pairs []Pair `json:"pairs"`
}

type Store struct {
	mu   sync.Mutex
	path string
	list []Pair
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ryadom", "desktop-pairs.json"), nil
}

func Load() (*Store, error) {
	p, err := Path()
	if err != nil {
		return &Store{path: "", list: nil}, err
	}
	s := &Store{path: p}
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return s, err
	}
	var doc fileDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return s, err
	}
	s.list = doc.Pairs
	return s, nil
}

func (s *Store) All() []Pair {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Pair, len(s.list))
	copy(out, s.list)
	return out
}

func (s *Store) Save(p Pair) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for i := range s.list {
		if s.list[i].HostID == p.HostID {
			s.list[i] = p
			found = true
			break
		}
	}
	if !found {
		s.list = append(s.list, p)
	}
	return s.flushLocked()
}

func (s *Store) flushLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(fileDoc{Pairs: s.list}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, raw, 0o600)
}

func EncodeID(id [16]byte) string { return hex.EncodeToString(id[:]) }
func EncodeKey(k [32]byte) string { return hex.EncodeToString(k[:]) }

func DecodeID(s string) ([16]byte, bool) {
	var out [16]byte
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 16 {
		return out, false
	}
	copy(out[:], b)
	return out, true
}

func DecodeKey(s string) ([32]byte, bool) {
	var out [32]byte
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return out, false
	}
	copy(out[:], b)
	return out, true
}
