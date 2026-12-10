package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
)

const (
	stateFolderName  = "beyond"
	databaseName     = "beyond.db"
	socketName       = "beyond.sock"
	defaultConfig    = "beyond.yaml"
	stateFolderMode  = 0o700
	maxConfigBytes   = 64 << 10
	socketEnv        = "BEYOND_SOCKET"
	runTokenEnv      = "BEYOND_RUN_TOKEN"
	stateHomeEnv     = "XDG_STATE_HOME"
	fallbackStateDir = ".local/state"
)

func stateFolder() (string, error) {
	base, inside, err := stateRoot()
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	if err := root.MkdirAll(inside, stateFolderMode); err != nil {
		return "", err
	}
	info, err := root.Stat(inside)
	if err != nil {
		return "", err
	}
	folder := filepath.Join(base, inside)
	if info.Mode().Perm() != stateFolderMode {
		return "", fmt.Errorf("%s must be mode 0700 (run: chmod 700 %s)", folder, folder)
	}
	return folder, nil
}

func stateRoot() (string, string, error) {
	if base := os.Getenv(stateHomeEnv); filepath.IsAbs(base) {
		return base, stateFolderName, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	return home, filepath.Join(fallbackStateDir, stateFolderName), nil
}

func socketPath() (string, error) {
	folder, err := stateFolder()
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, socketName), nil
}

func loadConfig(path string) (config.Config, error) {
	raw, err := readLimited(path, maxConfigBytes)
	if err != nil {
		return config.Config{}, err
	}
	return config.Parse(raw, clock.SystemZone())
}

func readLimited(path string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, errors.New(path + " is too large")
	}
	return raw, nil
}
