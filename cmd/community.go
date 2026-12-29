package cmd

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var dbIdentifier = regexp.MustCompile("^[A-Za-z0-9_]{1,64}$")

func validFinanceDB(name, user string) bool {
	if !dbIdentifier.MatchString(name) || !dbIdentifier.MatchString(user) || strings.EqualFold(user, "root") {
		return false
	}
	switch strings.ToLower(name) {
	case "mysql", "sys", "information_schema", "performance_schema":
		return false
	}
	return true
}

// Install by atomic link. A second process cannot replace an existing key or marker.
func installOnce(path, value string) error {
	t, e := os.CreateTemp(filepath.Dir(path), ".new-*")
	if e != nil {
		return e
	}
	defer os.Remove(t.Name())
	_, e = t.WriteString(value)
	if e == nil {
		e = t.Sync()
	}
	ce := t.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Link(t.Name(), path)
}
func provision(dir string) (string, error) {
	keyPath := filepath.Join(dir, "data", "app-key")
	installed := filepath.Join(dir, "data", "installed")
	storage := filepath.Join(dir, "storage", "instance")
	init := filepath.Join(dir, "data", "initialize")
	missing := func(path string) bool { _, err := os.Lstat(path); return os.IsNotExist(err) }
	if missing(keyPath) {
		if !missing(installed) || !missing(storage) || !missing(init) || len(os.Getenv("FF_ADMIN_INITIAL")) < 16 {
			return "", errors.New("首次部署请设置至少16位系统初始密码。已有实例请恢复原目录与密钥")
		}
		if e := installOnce(keyPath, rand.Text()+rand.Text()); e != nil {
			return "", e
		}
	}
	key, e := os.ReadFile(keyPath)
	if e != nil || len(key) < 32 {
		return "", errors.New("无法读取原实例密钥")
	}
	if missing(installed) {
		if missing(storage) {
			if e = installOnce(storage, fmt.Sprintf("%x", sha256.Sum256(key))); e != nil {
				return "", e
			}
		}
		// There is no printable setup code. Only the system administrator can invite the first user.
		if missing(init) {
			if e = installOnce(init, fmt.Sprintf("%x", sha256.Sum256([]byte(rand.Text())))); e != nil {
				return "", e
			}
		}
	}
	return keyPath, nil
}
