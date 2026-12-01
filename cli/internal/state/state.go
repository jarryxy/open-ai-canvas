package state

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var safeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

type Profile struct {
	Server          string `json:"server"`
	CanvasID        string `json:"canvasId,omitempty"`
	CredentialStore string `json:"credentialStore,omitempty"`
}

type Binding struct {
	SchemaVersion int     `json:"schemaVersion"`
	Server        string  `json:"server"`
	Space         string  `json:"space"`
	CanvasID      string  `json:"canvasId,omitempty"`
	ProjectID     string  `json:"projectId,omitempty"`
	DramaID       string  `json:"dramaId,omitempty"`
	SyncMode      string  `json:"syncMode,omitempty"`
	Entries       []Entry `json:"entries,omitempty"`
}

type Entry struct {
	Key        string `json:"key"`
	ObjectType string `json:"objectType"`
	File       string `json:"file"`
	SectionID  string `json:"sectionId,omitempty"`
	Title      string `json:"title,omitempty"`
}

type Journal struct {
	OperationID string          `json:"operationId"`
	Server      string          `json:"server"`
	Subject     string          `json:"subject"`
	Method      string          `json:"method"`
	Path        string          `json:"path"`
	Body        json.RawMessage `json:"body"`
	Hash        string          `json:"requestHash"`
	Stage       string          `json:"stage"`
	Response    json.RawMessage `json:"response,omitempty"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

type Store struct{ Root string }

func New() (*Store, error) {
	root := os.Getenv("YINGCE_STATE_DIR")
	if root == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		root = filepath.Join(base, "yingce")
	}
	if !filepath.IsAbs(root) {
		return nil, errors.New("YINGCE_STATE_DIR 必须是绝对路径")
	}
	if err := PrivateDir(root); err != nil {
		return nil, err
	}
	return &Store{Root: root}, nil
}

func PrivateDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("状态目录必须是普通目录")
	}
	return os.Chmod(path, 0700)
}

func ValidName(s string) bool { return safeName.MatchString(s) && s != "." && s != ".." }
func ID(prefix string) string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + hex.EncodeToString(b)
}
func Hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func (s *Store) Path(name string) (string, error) {
	if !ValidName(name) {
		return "", errors.New("非法状态文件名")
	}
	return filepath.Join(s.Root, name), nil
}
func (s *Store) Read(name string, v any) error {
	p, err := s.Path(name)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
func (s *Store) Write(name string, v any) error {
	p, err := s.Path(name)
	if err != nil {
		return err
	}
	return WriteJSON(p, v, 0600)
}
func (s *Store) Remove(name string) error {
	p, err := s.Path(name)
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func WriteJSON(path string, v any, mode os.FileMode) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".yingce-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(append(b, '\n'))
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}

func (s *Store) Profile(name string) (Profile, error) {
	var p Profile
	if !ValidName(name) {
		return p, errors.New("非法 profile 名称")
	}
	err := s.Read("profile-"+name+".json", &p)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return p, err
}
func (s *Store) SaveProfile(name string, p Profile) error {
	if !ValidName(name) {
		return errors.New("非法 profile 名称")
	}
	return s.Write("profile-"+name+".json", p)
}
func (s *Store) Journal(id string) (Journal, error) {
	var j Journal
	if !ValidName(id) {
		return j, errors.New("非法 operation ID")
	}
	err := s.Read("operation-"+id+".json", &j)
	return j, err
}
func (s *Store) SaveJournal(j Journal) error {
	j.UpdatedAt = time.Now().UTC()
	return s.Write("operation-"+j.OperationID+".json", j)
}

func FindBinding() (Binding, string, error) {
	var b Binding
	dir, err := os.Getwd()
	if err != nil {
		return b, "", err
	}
	for {
		p := filepath.Join(dir, ".yingce", "project.json")
		raw, e := os.ReadFile(p)
		if e == nil {
			if e = json.Unmarshal(raw, &b); e != nil {
				return b, p, e
			}
			if b.SchemaVersion != 1 {
				return b, p, fmt.Errorf("不支持 workspace schema %d", b.SchemaVersion)
			}
			return b, p, nil
		}
		if !errors.Is(e, os.ErrNotExist) {
			return b, p, e
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return b, "", nil
}
