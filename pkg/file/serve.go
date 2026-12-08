package file

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ServeEntry 把来源里的一个文件写进响应：inline 为在浏览器里打开，否则作为附件；可 Seek 的来源支持 Range。
func ServeEntry(ctx context.Context, store Store, p string, inline bool, w http.ResponseWriter, r *http.Request) error {
	rc, entry, err := store.Open(ctx, p)
	if err != nil {
		return err
	}
	defer rc.Close()
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", disposition+`; filename="`+entry.Name+`"`)
	var mod time.Time
	if entry.UpdateTime != nil {
		mod = entry.UpdateTime.AsTime()
	}
	if seeker, ok := rc.(io.ReadSeeker); ok {
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, entry.Name, mod, seeker)
		return nil
	}
	ctype := mime.TypeByExtension(filepath.Ext(entry.Name))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ctype)
	if entry.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatUint(entry.Size, 10))
	}
	_, err = io.Copy(w, rc)
	return err
}

// ZipTo 把来源里的若干文件或文件夹实时打包成 name.zip 写进响应；文件夹以自己的名字为顶层目录。
func ZipTo(ctx context.Context, store Store, roots []string, name string, w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.zip"`)
	zw := zip.NewWriter(w)
	defer zw.Close()
	for _, root := range roots {
		entry, err := store.Stat(ctx, root)
		if err != nil {
			return err
		}
		base := entry.Name
		if base == "" {
			base = path.Base(strings.ReplaceAll(strings.TrimRight(root, "/\\"), "\\", "/"))
		}
		if entry.IsDir {
			err = zipDir(ctx, store, root, base, zw)
		} else {
			err = zipFile(ctx, store, root, base, zw)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func zipDir(ctx context.Context, store Store, dir, rel string, zw *zip.Writer) error {
	entries, err := store.List(ctx, dir, SortByName, false)
	if err != nil {
		return err
	}
	for _, e := range entries {
		sub := rel + "/" + e.Name
		if e.IsDir {
			err = zipDir(ctx, store, e.Path, sub, zw)
		} else {
			err = zipFile(ctx, store, e.Path, sub, zw)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func zipFile(ctx context.Context, store Store, p, rel string, zw *zip.Writer) error {
	rc, _, err := store.Open(ctx, p)
	if err != nil {
		return err
	}
	defer rc.Close()
	fw, err := zw.Create(rel)
	if err != nil {
		return err
	}
	_, err = io.Copy(fw, rc)
	return err
}

// ErrCountLimit 文件夹太大，没有数完。
var ErrCountLimit = errors.New("文件夹里的条目太多")

// Count 数文件夹里的全部文件与总大小，最多看 maxEntries 个条目。
func Count(ctx context.Context, store Store, dir string, maxEntries int) (int64, uint64, error) {
	var files int64
	var size uint64
	seen := 0
	var walk func(p string) error
	walk = func(p string) error {
		entries, err := store.List(ctx, p, SortByName, false)
		if err != nil {
			return err
		}
		seen += len(entries)
		if seen > maxEntries {
			return ErrCountLimit
		}
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if e.IsDir {
				if err := walk(e.Path); err != nil {
					return err
				}
				continue
			}
			files++
			size += e.Size
		}
		return nil
	}
	if err := walk(dir); err != nil {
		return 0, 0, err
	}
	return files, size, nil
}
