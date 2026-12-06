package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"virtualblend/internal/zstd"
)

const rnnoisePackageURL = "https://mirror.msys2.org/mingw/ucrt64/mingw-w64-ucrt-x86_64-rnnoise-0.2-2-any.pkg.tar.zst"
const rnnoisePackageSHA = "6892ed69c436e9d5f006df8b3fcf7efb2f57d556338db545eb8e2d6e55a820cf"
const rnnoiseDLL = "librnnoise-0.dll"

func rnnoiseDir() (string, error) {
	d, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(d, "VirtualBlend", "rnnoise"), nil
}
func installRNNoise() error {
	client := &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 8 {
			return fmt.Errorf("Unsafe download redirect")
		}
		return nil
	}}
	resp, err := client.Get(rnnoisePackageURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Download returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != rnnoisePackageSHA {
		return fmt.Errorf("RNNoise package checksum mismatch; nothing installed")
	}
	dll, license, err := extractRNNoise(data)
	if err != nil {
		return err
	}
	dir, err := rnnoiseDir()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "LICENSE.txt"), license, 0600); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "rnnoise-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(dll); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, rnnoiseDLL))
}
func extractRNNoise(data []byte) (dll, license []byte, err error) {
	t := tar.NewReader(io.LimitReader(zstd.NewReader(bytes.NewReader(data)), 16<<20))
	for {
		h, e := t.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, nil, e
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		switch strings.TrimPrefix(h.Name, "./") {
		case "ucrt64/bin/" + rnnoiseDLL:
			dll, e = io.ReadAll(io.LimitReader(t, 8<<20))
		case "ucrt64/share/licenses/rnnoise/LICENSE":
			license, e = io.ReadAll(io.LimitReader(t, 128<<10))
		}
		if e != nil {
			return nil, nil, e
		}
	}
	if len(dll) < 2 || string(dll[:2]) != "MZ" || len(license) == 0 {
		return nil, nil, fmt.Errorf("Package does not contain expected RNNoise DLL and license")
	}
	return dll, license, nil
}
