package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dimkarp93/install-libs/pathreport"
	"github.com/dimkarp93/install-libs/xdgpath"
)

type config struct {
	VM     string `json:"vm"`
	AM     string `json:"am"`
	VMCert string `json:"vm_cert"`
	VMKey  string `json:"vm_key"`
	AMCert string `json:"am_cert"`
	AMKey  string `json:"am_key"`
}

func configPath() (string, error) {
	primary := filepath.Join(xdgpath.ConfigDir("alerts-cli"), "config.json")
	home, err := os.UserHomeDir()
	if err != nil {
		return primary, nil
	}
	legacy := filepath.Join(home, ".config", "alerts-cli", "config.json")
	return xdgpath.WithLegacy(primary, legacy), nil
}

func pathEntries() []pathreport.Entry {
	path, err := configPath()
	if err != nil {
		return nil
	}
	return []pathreport.Entry{{Name: "config", Path: path}}
}

func loadConfig() (config, error) {
	path, err := configPath()
	if err != nil {
		return config{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return config{}, fmt.Errorf("не удалось прочитать %s: %w (создайте файл с полями \"vm\" и \"am\" — адресами VictoriaMetrics и Alertmanager)", path, err)
	}
	var c config
	if err := json.Unmarshal(data, &c); err != nil {
		return config{}, fmt.Errorf("%s: %w", path, err)
	}
	if c.VM == "" {
		return config{}, fmt.Errorf("%s: не задано поле \"vm\"", path)
	}
	if c.AM == "" {
		return config{}, fmt.Errorf("%s: не задано поле \"am\"", path)
	}
	if (c.VMCert == "") != (c.VMKey == "") {
		return config{}, fmt.Errorf("%s: поля \"vm_cert\" и \"vm_key\" задаются только вместе", path)
	}
	if (c.AMCert == "") != (c.AMKey == "") {
		return config{}, fmt.Errorf("%s: поля \"am_cert\" и \"am_key\" задаются только вместе", path)
	}
	return c, nil
}

func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return filepath.Join(home, strings.TrimPrefix(p, "~"))
}

func newHTTPClient(certFile, keyFile string, timeout time.Duration) (*http.Client, error) {
	client := &http.Client{Timeout: timeout}
	if certFile == "" {
		return client, nil
	}
	cert, err := tls.LoadX509KeyPair(expandHome(certFile), expandHome(keyFile))
	if err != nil {
		return nil, fmt.Errorf("клиентский сертификат %s: %w", certFile, err)
	}
	if leaf := cert.Leaf; leaf != nil && time.Now().After(leaf.NotAfter) {
		return nil, fmt.Errorf("клиентский сертификат %s истёк %s (для Teleport: tsh apps login <app>)", certFile, leaf.NotAfter.Format(time.RFC3339))
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{Certificates: []tls.Certificate{cert}}
	client.Transport = transport
	return client, nil
}
