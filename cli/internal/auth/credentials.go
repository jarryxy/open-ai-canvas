package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"yingce/cli/internal/state"
)

type Credentials struct {
	AccessToken      string    `json:"accessToken"`
	RefreshToken     string    `json:"refreshToken"`
	ExpiresAt        time.Time `json:"expiresAt"`
	RefreshExpiresAt time.Time `json:"refreshExpiresAt"`
	GrantID          string    `json:"grantId"`
	Subject          string    `json:"subject,omitempty"`
	RefreshID        string    `json:"refreshId,omitempty"`
}

type Vault struct {
	Store                    *state.Store
	Profile, Server, Backend string
}

func (v Vault) key() string {
	return "https://yingce.local/" + state.Hash([]byte(v.Server+"\x00"+v.Profile))
}
func (v Vault) file() string { return "credentials-" + state.Hash([]byte(v.key())) + ".json" }
func (v Vault) helper() (string, error) {
	names := map[string]string{"darwin": "docker-credential-osxkeychain", "linux": "docker-credential-secretservice", "windows": "docker-credential-wincred"}
	name := names[runtime.GOOS]
	if name == "" {
		return "", errors.New("当前系统未提供安全存储 helper")
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("找不到系统安全存储 helper %s；安装该 helper，或显式使用 --credential-store file", name)
	}
	return p, nil
}
func (v Vault) Check() error {
	if v.Backend == "file" {
		return nil
	}
	if v.Backend != "" && v.Backend != "keyring" {
		return errors.New("credential-store 只支持 keyring 或 file")
	}
	_, err := v.helper()
	return err
}
func (v Vault) Load(ctx context.Context) (Credentials, error) {
	var c Credentials
	if v.Backend == "file" {
		err := v.Store.Read(v.file(), &c)
		return c, err
	}
	h, err := v.helper()
	if err != nil {
		return c, err
	}
	cmd := exec.CommandContext(ctx, h, "get")
	cmd.Stdin = strings.NewReader(v.key() + "\n")
	raw, err := cmd.Output()
	if err != nil {
		return c, errors.New("安全存储中无当前站点凭据，请 auth login")
	}
	var out struct{ Secret string }
	if err = json.Unmarshal(raw, &out); err != nil {
		return c, errors.New("安全存储返回无效响应")
	}
	err = json.Unmarshal([]byte(out.Secret), &c)
	return c, err
}
func (v Vault) Save(ctx context.Context, c Credentials) error {
	if v.Backend == "file" {
		return v.Store.Write(v.file(), c)
	}
	h, err := v.helper()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]string{"ServerURL": v.key(), "Username": "yingce-cli", "Secret": string(raw)})
	cmd := exec.CommandContext(ctx, h, "store")
	cmd.Stdin = bytes.NewReader(payload)
	if err = cmd.Run(); err != nil {
		return errors.New("系统安全存储写入失败；凭据未保存")
	}
	return nil
}
func (v Vault) Delete(ctx context.Context) error {
	if v.Backend == "file" {
		return v.Store.Remove(v.file())
	}
	h, err := v.helper()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, h, "erase")
	cmd.Stdin = strings.NewReader(v.key() + "\n")
	if err = cmd.Run(); err != nil {
		return errors.New("系统安全存储清理失败")
	}
	return nil
}
func Missing(err error) bool { return errors.Is(err, os.ErrNotExist) }
