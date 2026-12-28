package auth

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"lumehub/internal/model"
	"lumehub/internal/store"
)

// ResourceDir 校验静态资源路径：加密目录校验 ?k= / ?vg= / ?vp=；私密目录直链不拦截。
func ResourceDir(m *Manager, st *store.Store, root http.FileSystem) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-cache, must-revalidate")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := path.Clean("/" + r.URL.Path)
		segs := strings.Split(strings.Trim(p, "/"), "/")
		if len(segs) == 0 || segs[0] == "." {
			http.NotFound(w, r)
			return
		}

		// 全局短链：/resource/{stem}（不含一级/二级目录）
		if len(segs) == 1 {
			if _, _, isFolder := st.LookupFolderInCategories(segs[0]); !isFolder {
				if fk, rel, rev, ok := resolveGlobalLinkStem(st, segs[0], r.URL.Query().Get("original") == "1"); ok {
					if !allowResourceAccess(m, st, r, w, fk) {
						return
					}
					serveResourcePath(w, r, root, "/"+fk+"/"+rel, rev)
					return
				}
			}
		}

		fk, tail, okPath := resolveFolderFromResourcePath(st, segs)
		if !okPath {
			http.NotFound(w, r)
			return
		}
		if fk == ".." || strings.Contains(fk, "\\") {
			http.NotFound(w, r)
			return
		}
		if !allowResourceAccess(m, st, r, w, fk) {
			return
		}

		if len(tail) == 3 && tail[0]+"/"+tail[1]+"/" == store.PreviewPrefix && strings.HasSuffix(tail[2], ".jpg") {
			data, err := st.ItemPreview(r.Context(), fk, strings.TrimSuffix(tail[2], ".jpg"))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Cache-Control", "private, no-cache")
			w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(data)))
			http.ServeContent(w, r, tail[2], time.Time{}, bytes.NewReader(data))
			return
		}

		rel, rev, active := st.ActiveResource(fk, strings.Join(tail, "/"), store.ResourcePath)
		if !active {
			http.NotFound(w, r)
			return
		}
		serveResourcePath(w, r, root, "/"+fk+"/"+rel, rev)
	})
}

func allowResourceAccess(m *Manager, st *store.Store, r *http.Request, w http.ResponseWriter, folderKey string) bool {
	maj, sub, ok := st.LookupFolderInCategories(folderKey)
	if !ok {
		return true
	}
	if model.FolderResourceRequiresViewKey(maj, sub) {
		passHash := model.FolderEncryptedPasswordHash(maj, sub)
		sawKey := false
		for _, key := range []string{
			strings.TrimSpace(r.URL.Query().Get("vg")),
			strings.TrimSpace(r.URL.Query().Get("vp")),
			strings.TrimSpace(r.URL.Query().Get("k")),
		} {
			if key == "" {
				continue
			}
			sawKey = true
			if m.ValidViewGrant(folderKey, key) {
				return true
			}
			if passHash != "" && model.PasswordHashMatches(passHash, key) {
				return true
			}
		}
		if sawKey {
			http.Error(w, "Access denied: invalid view key.", http.StatusForbidden)
			return false
		}
		http.Error(w, "Access denied: missing view key. Use ?k=YOUR_KEY.", http.StatusForbidden)
		return false
	}
	return true
}

// Validate the current item before reusing bytes. Second-resolution dates alone
// can return a stale 304 after two replacements in a single second.
func serveResourcePath(w http.ResponseWriter, r *http.Request, root http.FileSystem, internalPath, revision string) {
	file, err := root.Open(internalPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	version := fmt.Sprintf("%s\x00%s\x00%d\x00%d", internalPath, revision, info.Size(), info.ModTime().UnixNano())
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(version))))
	http.ServeContent(w, r, info.Name(), time.Time{}, file)
}

func resolveGlobalLinkStem(st *store.Store, alias string, original bool) (folderKey, rel, revision string, ok bool) {
	lookup := store.PublishedAlias
	if original {
		lookup = store.OriginalAlias
	}
	doc, err := st.ReadCategories()
	if err != nil {
		return "", "", "", false
	}
	for _, maj := range doc.Categories {
		for _, sub := range maj.Subcategories {
			fk := strings.TrimSpace(sub.FolderKey)
			if fk == "" {
				continue
			}
			if rel, rev, ok := st.ActiveResource(fk, alias, lookup); ok {
				return fk, rel, rev, true
			}
		}
	}
	return "", "", "", false
}

func rewriteResourcePathByAlias(st *store.Store, folderKey string, tail []string) (string, bool) {
	rel, _, ok := st.ActiveResource(folderKey, strings.Join(tail, "/"), store.ResourcePath)
	if !ok {
		return "", false
	}
	return "/" + folderKey + "/" + rel, true
}

func resolveFolderFromResourcePath(st *store.Store, segs []string) (folderKey string, tail []string, ok bool) {
	if len(segs) == 0 {
		return "", nil, false
	}
	if _, _, exists := st.LookupFolderInCategories(segs[0]); exists {
		return segs[0], segs[1:], true
	}
	if len(segs) >= 2 {
		majorKey := strings.TrimSpace(strings.ToLower(segs[0]))
		candidate := strings.TrimSpace(segs[1])
		maj, _, exists := st.LookupFolderInCategories(candidate)
		if exists {
			mk := strings.TrimSpace(strings.ToLower(maj.Key))
			if mk != "" && mk == majorKey {
				return candidate, segs[2:], true
			}
		}
	}
	return "", nil, false
}
