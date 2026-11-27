package pairs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	s := &Store{path: filepath.Join(dir, "desktop-pairs.json")}
	var id [16]byte
	var key [32]byte
	id[1] = 9
	key[2] = 7
	if err := s.Save(Pair{Name: "pc", Host: "10.0.0.2", Port: 49502, HostID: EncodeID(id), Key: EncodeKey(key)}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	var doc fileDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Pairs) != 1 || doc.Pairs[0].Name != "pc" || doc.Pairs[0].Port != 49502 {
		t.Fatalf("%+v", doc)
	}
	if doc.Pairs[0].HostID != EncodeID(id) {
		t.Fatal(doc.Pairs[0].HostID)
	}
}
