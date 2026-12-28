package stdlib

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/sabtain05/engo/internal/object"
)

const DefaultMaxFileSize int64 = 10 * 1024 * 1024

const maxSymlinkHops = 40

var ErrSecurityPolicy = errors.New("security policy violation")

type IOPolicy struct {
	DisableIO   bool
	AllowDir    string
	MaxFileSize int64
	VirtualFS   map[string]string
	Env         map[string]string
}

func cleanVirtualPath(rawPath string) (string, error) {
	if rawPath == "" || strings.ContainsRune(rawPath, 0) {
		return "", fmt.Errorf("invalid file path")
	}
	if hasUnsafeWindowsPath(rawPath) {
		return "", fmt.Errorf("%w: path %q is not allowed", ErrSecurityPolicy, rawPath)
	}
	normalized := strings.ReplaceAll(rawPath, `\`, "/")
	cleaned := path.Clean(normalized)
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: path %q is outside virtual filesystem", ErrSecurityPolicy, rawPath)
	}
	return cleaned, nil
}

func (p IOPolicy) LookupEnv(key string) (string, error) {
	if p.DisableIO {
		return "", fmt.Errorf("%w: environment access is disabled", ErrSecurityPolicy)
	}
	if p.Env != nil {
		return p.Env[key], nil
	}
	return os.Getenv(key), nil
}

func (p IOPolicy) maxBytes() int64 {
	if p.MaxFileSize <= 0 {
		return DefaultMaxFileSize
	}
	return p.MaxFileSize
}

func isReservedWindowsName(name string) bool {
	base := strings.ToUpper(name)
	if dot := strings.IndexByte(base, '.'); dot >= 0 {
		base = base[:dot]
	}
	switch base {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}

func hasUnsafeWindowsPath(rawPath string) bool {
	if strings.HasPrefix(rawPath, `\\`) || strings.HasPrefix(rawPath, "//") {
		return true
	}
	cleaned := strings.ReplaceAll(rawPath, `\`, "/")
	for _, part := range strings.Split(cleaned, "/") {
		if part != "" && isReservedWindowsName(part) {
			return true
		}
	}
	return false
}

func (p IOPolicy) ResolvePath(rawPath string) (string, error) {
	if p.DisableIO {
		return "", fmt.Errorf("%w: file I/O is disabled", ErrSecurityPolicy)
	}
	if rawPath == "" || strings.ContainsRune(rawPath, 0) {
		return "", fmt.Errorf("invalid file path")
	}
	if p.VirtualFS != nil {
		return cleanVirtualPath(rawPath)
	}
	if p.AllowDir == "" {
		return rawPath, nil
	}
	if hasUnsafeWindowsPath(rawPath) {
		return "", fmt.Errorf("%w: path %q is not allowed", ErrSecurityPolicy, rawPath)
	}

	rootAbs, err := filepath.Abs(p.AllowDir)
	if err != nil {
		return "", fmt.Errorf("%w: invalid allowed directory %q", ErrSecurityPolicy, p.AllowDir)
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", fmt.Errorf("%w: allowed directory %q is not accessible", ErrSecurityPolicy, p.AllowDir)
	}

	targetAbs, err := filepath.Abs(rawPath)
	if err != nil {
		return "", fmt.Errorf("invalid file path %q: %s", rawPath, err)
	}
	targetReal, err := resolveWithSymlinks(targetAbs, 0)
	if err != nil {
		return "", fmt.Errorf("%w: could not resolve file path %q", ErrSecurityPolicy, rawPath)
	}

	rel, err := filepath.Rel(rootReal, targetReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%w: %q is outside allowed directory", ErrSecurityPolicy, rawPath)
	}
	return targetReal, nil
}

func resolveWithSymlinks(absPath string, hops int) (string, error) {
	if hops > maxSymlinkHops {
		return "", fmt.Errorf("too many symbolic links")
	}
	cur := filepath.Clean(absPath)
	var missing []string

	for {
		realPath, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				realPath = filepath.Join(realPath, missing[i])
			}
			return filepath.Clean(realPath), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if fi, lerr := os.Lstat(cur); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			linkTarget, rerr := os.Readlink(cur)
			if rerr != nil {
				return "", rerr
			}
			if !filepath.IsAbs(linkTarget) {
				linkTarget = filepath.Join(filepath.Dir(cur), linkTarget)
			}
			for i := len(missing) - 1; i >= 0; i-- {
				linkTarget = filepath.Join(linkTarget, missing[i])
			}
			return resolveWithSymlinks(linkTarget, hops+1)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return absPath, nil
		}
		missing = append(missing, filepath.Base(cur))
		cur = parent
	}
}

func (p IOPolicy) ReadFile(rawPath string) (string, error) {
	resolved, err := p.ResolvePath(rawPath)
	if err != nil {
		return "", err
	}
	if p.VirtualFS != nil {
		data, ok := p.VirtualFS[resolved]
		if !ok {
			return "", fmt.Errorf("could not read file %q: file does not exist", rawPath)
		}
		if limit := p.maxBytes(); int64(len(data)) > limit {
			return "", fmt.Errorf("file %q exceeds maximum allowed size (%d bytes)", rawPath, limit)
		}
		return data, nil
	}
	f, err := os.Open(resolved)
	if err != nil {
		return "", fmt.Errorf("could not read file %q: %s", rawPath, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("could not read file %q: %s", rawPath, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("could not read file %q: path is a directory", rawPath)
	}

	limit := p.maxBytes()
	if info.Size() > limit {
		return "", fmt.Errorf("file %q exceeds maximum allowed size (%d bytes)", rawPath, limit)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", fmt.Errorf("could not read file %q: %s", rawPath, err)
	}
	if int64(len(data)) > limit {
		return "", fmt.Errorf("file %q exceeds maximum allowed size (%d bytes)", rawPath, limit)
	}
	return string(data), nil
}

func (p IOPolicy) WriteFile(rawPath, content string) error {
	resolved, err := p.ResolvePath(rawPath)
	if err != nil {
		return err
	}
	if limit := p.maxBytes(); int64(len(content)) > limit {
		return fmt.Errorf("write to %q exceeds maximum allowed size (%d bytes)", rawPath, limit)
	}
	if p.VirtualFS != nil {
		p.VirtualFS[resolved] = content
		return nil
	}
	if err := os.WriteFile(resolved, []byte(content), 0o644); err != nil {
		return fmt.Errorf("could not write file %q: %s", rawPath, err)
	}
	return nil
}

func (p IOPolicy) AppendFile(rawPath, content string) error {
	resolved, err := p.ResolvePath(rawPath)
	if err != nil {
		return err
	}
	limit := p.maxBytes()
	if int64(len(content)) > limit {
		return fmt.Errorf("append to %q exceeds maximum allowed size (%d bytes)", rawPath, limit)
	}
	if p.VirtualFS != nil {
		existing := p.VirtualFS[resolved]
		if int64(len(existing))+int64(len(content)) > limit {
			return fmt.Errorf("append to %q exceeds maximum allowed size (%d bytes)", rawPath, limit)
		}
		p.VirtualFS[resolved] = existing + content
		return nil
	}
	if info, err := os.Stat(resolved); err == nil && info.Size()+int64(len(content)) > limit {
		return fmt.Errorf("append to %q exceeds maximum allowed size (%d bytes)", rawPath, limit)
	}
	f, err := os.OpenFile(resolved, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("could not append to file %q: %s", rawPath, err)
	}
	defer f.Close()
	if _, err := f.WriteString(content); err != nil {
		return fmt.Errorf("could not append to file %q: %s", rawPath, err)
	}
	return nil
}

func (p IOPolicy) FileExists(rawPath string) (bool, error) {
	resolved, err := p.ResolvePath(rawPath)
	if err != nil {
		return false, err
	}
	if p.VirtualFS != nil {
		_, ok := p.VirtualFS[resolved]
		return ok, nil
	}
	_, err = os.Stat(resolved)
	return err == nil, nil
}

func IsFileIOBuiltin(name string) bool {
	return name == "read_file" || name == "write_file" || name == "append_file" || name == "file_exists"
}

func CallFileIO(name string, policy IOPolicy, args ...object.Object) (object.Object, error) {
	path, err := expectString(name, args[0])
	if err != nil {
		return nil, err
	}
	switch name {
	case "read_file":
		data, err := policy.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return &object.String{Value: data}, nil
	case "file_exists":
		exists, err := policy.FileExists(path)
		if err != nil {
			return nil, err
		}
		return object.FromBool(exists), nil
	case "write_file", "append_file":
		content, err := expectString(name, args[1])
		if err != nil {
			return nil, err
		}
		if name == "write_file" {
			err = policy.WriteFile(path, content)
		} else {
			err = policy.AppendFile(path, content)
		}
		if err != nil {
			return nil, err
		}
		return object.Nothing, nil
	}
	return nil, fmt.Errorf("unknown file I/O builtin: %s", name)
}
