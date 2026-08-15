package platformfiles

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type LocalObjectStore struct {
	root string
}

func NewLocalObjectStore(root string) (*LocalObjectStore, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("platform file storage directory is required")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absolute, 0o750); err != nil {
		return nil, err
	}
	return &LocalObjectStore{root: absolute}, nil
}

func (s *LocalObjectStore) Put(ctx context.Context, key string, reader io.Reader, maxBytes int64) (int64, string, error) {
	target, err := s.resolve(key)
	if err != nil {
		return 0, "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return 0, "", err
	}
	temporary, err := os.CreateTemp(filepath.Dir(target), ".upload-*")
	if err != nil {
		return 0, "", err
	}
	temporaryName := temporary.Name()
	defer func() { _ = os.Remove(temporaryName) }()
	hash := sha256.New()
	limited := io.LimitReader(reader, maxBytes+1)
	written, copyErr := io.Copy(io.MultiWriter(temporary, hash), &contextReader{ctx: ctx, reader: limited})
	closeErr := temporary.Close()
	if copyErr != nil {
		return 0, "", copyErr
	}
	if closeErr != nil {
		return 0, "", closeErr
	}
	if written > maxBytes {
		return 0, "", ErrTooLarge
	}
	if err := os.Chmod(temporaryName, 0o640); err != nil {
		return 0, "", err
	}
	if err := os.Rename(temporaryName, target); err != nil {
		return 0, "", err
	}
	return written, hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *LocalObjectStore) Inspect(ctx context.Context, key string, maxBytes int64) (int64, string, error) {
	reader, err := s.Open(ctx, key)
	if err != nil {
		return 0, "", err
	}
	defer reader.Close()
	hash := sha256.New()
	written, err := io.Copy(hash, &contextReader{ctx: ctx, reader: io.LimitReader(reader, maxBytes+1)})
	if err != nil {
		return 0, "", err
	}
	if written > maxBytes {
		return 0, "", ErrTooLarge
	}
	return written, hex.EncodeToString(hash.Sum(nil)), nil
}

func (s *LocalObjectStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	reader, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return reader, err
}

func (s *LocalObjectStore) Quarantine(_ context.Context, key string) error {
	source, err := s.resolve(key)
	if err != nil {
		return err
	}
	target, err := s.resolve(filepath.Join(".quarantine", key))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	if err := os.Rename(source, target); errors.Is(err, os.ErrNotExist) {
		return nil
	} else {
		return err
	}
}

func (s *LocalObjectStore) Remove(_ context.Context, key string) error {
	path, err := s.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else {
		return err
	}
}

func (s *LocalObjectStore) resolve(key string) (string, error) {
	key = filepath.FromSlash(strings.TrimSpace(key))
	if key == "" || filepath.IsAbs(key) {
		return "", ErrInvalidInput
	}
	clean := filepath.Clean(key)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrInvalidInput
	}
	path := filepath.Join(s.root, clean)
	relative, err := filepath.Rel(s.root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", ErrInvalidInput
	}
	return path, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(buffer []byte) (int, error) {
	select {
	case <-r.ctx.Done():
		return 0, r.ctx.Err()
	default:
		return r.reader.Read(buffer)
	}
}
