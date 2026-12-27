package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"lumehub/internal/auth"
	"lumehub/internal/config"
	"lumehub/internal/model"
	"lumehub/internal/ordering"
	"lumehub/internal/store"
)

func normalizeItemSortBy(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	switch s {
	case "updated_at":
		return "updated_at"
	case "sort", "custom":
		return "sort"
	default:
		return "uploaded_at"
	}
}

func withViewKeyParam(rawURL, viewPass string) string {
	if strings.TrimSpace(viewPass) == "" {
		return rawURL
	}
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return rawURL + sep + "k=" + url.QueryEscape(viewPass)
}

func (h *Handler) resolveFolderViewAccess(r *http.Request, folderKey string, maj model.Category, sub model.Subcategory) (accessKey string, ok bool) {
	if !model.FolderRequiresEncryptedPassword(maj, sub) {
		return "", true
	}
	passHash := model.FolderEncryptedPasswordHash(maj, sub)
	if passHash == "" {
		return "", false
	}
	for _, key := range []string{
		strings.TrimSpace(r.URL.Query().Get("vg")),
		strings.TrimSpace(r.URL.Query().Get("vp")),
		strings.TrimSpace(r.URL.Query().Get("k")),
	} {
		if key == "" {
			continue
		}
		if h.auth.ValidViewGrant(folderKey, key) {
			return key, true
		}
		if model.PasswordHashMatches(passHash, key) {
			return key, true
		}
	}
	return "", false
}

func itemShortPath(folderKey string, it model.Item) string {
	rel := strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(it.Filename)), "/")
	if rel == "" {
		rel = strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(it.LinkName)), "/")
	}
	if rel == "" {
		return "/resource/" + folderKey
	}
	return "/resource/" + folderKey + "/" + rel
}

func itemCanonicalResourceRel(it model.Item) string {
	return strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(it.Filename)), "/")
}

func itemEditedResourceRel(it model.Item) string {
	return strings.TrimLeft(filepath.ToSlash(strings.TrimSpace(it.EditedFilename)), "/")
}

func itemDisplayResourceRel(it model.Item) string {
	if it.UseEdited {
		if rel := itemEditedResourceRel(it); rel != "" {
			return rel
		}
	}
	return itemCanonicalResourceRel(it)
}

func itemFormatFromRel(rel string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(rel), "."))
	if ext == "jpeg" {
		return "jpg"
	}
	return ext
}

func itemMediaKindFromFormat(format string) string {
	switch format {
	case "jpg", "jpeg", "png", "webp", "gif", "svg", "bmp", "avif", "ico", "heic", "heif", "jfif", "tif", "tiff":
		return "image"
	case "mp4", "webm", "mov", "mkv", "avi", "m4v", "wmv", "flv":
		return "video"
	case "mp3", "wav", "flac", "aac", "ogg", "m4a", "wma", "opus", "oga":
		return "audio"
	case "zip", "rar", "7z", "tar", "gz", "bz2", "xz":
		return "archive"
	case "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "md", "rtf", "csv", "markdown", "tsv", "json", "xml", "yaml", "yml", "log", "ini", "toml", "srt", "vtt", "css", "js", "ts", "html", "htm", "sql", "py", "go":
		return "document"
	default:
		return "other"
	}
}

func itemShortResourceRel(it model.Item) string {
	if ln := strings.TrimSpace(it.LinkName); ln != "" {
		return strings.TrimLeft(filepath.ToSlash(ln), "/")
	}
	return itemCanonicalResourceRel(it)
}

func itemShortURLPath(it model.Item) string {
	ln := strings.TrimSpace(it.LinkName)
	if ln == "" {
		return ""
	}
	stem := strings.TrimSuffix(filepath.Base(ln), filepath.Ext(ln))
	if stem == "" {
		return ""
	}
	return "/resource/" + url.PathEscape(stem)
}

func resourceBasePath(major model.Category, folderKey string) string {
	mk := strings.TrimSpace(strings.ToLower(major.Key))
	if mk == "" {
		return "/resource/" + folderKey
	}
	return "/resource/" + mk + "/" + folderKey
}

type Handler struct {
	store *store.Store
	auth  *auth.Manager

	duoyu duoYuLogin
	log   *log.Logger
}

func NewHandler(s *store.Store, am *auth.Manager, lg *log.Logger) *Handler {
	if lg == nil {
		lg = log.Default()
	}
	return &Handler{
		store: s,
		auth:  am,

		duoyu: duoYuLogin{flows: make(map[string]duoYuFlow)},
		log:   lg,
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/categories", h.handleCategories)
	mux.HandleFunc("PATCH /api/categories/visibility", h.handleCategoriesVisibilityPatch)
	mux.HandleFunc("PATCH /api/categories/name", h.handleCategoriesNamePatch)
	mux.HandleFunc("PATCH /api/categories/folder-key", h.handleCategoriesFolderKeyPatch)
	mux.HandleFunc("PATCH /api/categories/sub-major", h.handleCategoriesSubMajorPatch)
	mux.HandleFunc("PATCH /api/categories/nav-order", h.handleCategoriesNavOrderPatch)
	mux.HandleFunc("PATCH /api/categories/api-settings", h.handleCategoriesAPISettingsPatch)
	// Public API endpoints (authenticated via API key)
	mux.HandleFunc("/api/v1/", h.handlePublicAPI)
	mux.HandleFunc("POST /api/categories/major", h.handleCategoriesCreateMajor)
	mux.HandleFunc("POST /api/categories/sub", h.handleCategoriesCreateSub)
	mux.HandleFunc("DELETE /api/categories/major", h.handleCategoriesDeleteMajor)
	mux.HandleFunc("DELETE /api/categories/sub", h.handleCategoriesDeleteSub)
	mux.HandleFunc("/api/category/", h.handleCategoryPath)
	mux.HandleFunc("/api/auth/logout", h.handleAuthLogout)
	mux.HandleFunc("/api/auth/status", h.handleAuthStatus)
	mux.HandleFunc("GET /api/auth/me", h.handleAuthMeGet)
	mux.HandleFunc("POST /api/auth/duoyu/start", h.startDuoYu)
	mux.HandleFunc("GET "+config.DuoYuCallback, h.finishDuoYu)
	mux.HandleFunc("/api/", http.NotFound)
	mux.HandleFunc("/auth/", http.NotFound)
	mux.HandleFunc("GET /api/storage", h.handleStorageGet)
	mux.HandleFunc("PATCH /api/storage", h.handleStoragePatch)
	mux.HandleFunc("POST /api/storage/recalculate", h.handleStorageRecalculate)
	mux.HandleFunc("GET /api/trash", h.handleTrashList)
	mux.HandleFunc("DELETE /api/trash", h.handleTrashList)
	mux.HandleFunc("/api/trash/", h.handleTrashPath)
}

func (h *Handler) handleCategories(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	doc, err := h.store.ReadCategories()
	if err != nil {
		h.log.Printf("categories: %v", err)
		http.Error(w, "failed to read categories", http.StatusInternalServerError)
		return
	}
	cats := slices.Clone(doc.Categories)
	ordering.SortCategoriesInPlace(cats)
	for i := range cats {
		subs := slices.Clone(cats[i].Subcategories)
		ordering.SortSubcategoriesInPlace(subs)
		cats[i].Subcategories = subs
	}
	out := *doc
	out.Categories = cats
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(&out)
}

// handleCategoryPath:
//   - GET /api/category/{folderKey}
//   - PATCH /api/category/{folderKey}/layout
//   - PATCH /api/category/{folderKey}/item-order
//   - DELETE /api/category/{folderKey}/items/{itemId}
//   - PATCH /api/category/{folderKey}/items/{itemId}
//   - POST /api/category/{folderKey}/items/{itemId}/transfer
//   - POST /api/category/{folderKey}/upload
//   - POST /api/category/{folderKey}/upload/session
//   - GET /api/category/{folderKey}/upload/session/{id}
//   - DELETE /api/category/{folderKey}/upload/session/{id}
//   - PUT /api/category/{folderKey}/upload/session/{id}/chunk/{index}
//   - POST /api/category/{folderKey}/upload/session/{id}/complete
func (h *Handler) handleCategoryPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/category/")
	rest = strings.Trim(rest, "/")
	if rest == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(rest, "/")
	folderKey := parts[0]

	if len(parts) == 1 && r.Method == http.MethodGet {
		h.getCategory(w, r, folderKey)
		return
	}
	// Reading a gallery and submitting its view password are available to viewers.
	viewUnlock := len(parts) == 2 && parts[1] == "view-unlock" && r.Method == http.MethodPost
	var owner string
	if !viewUnlock {
		user, ok := h.requirePermission(w, r, "manage_layout")
		if !ok {
			return
		}
		owner = user.ID
	}
	if len(parts) == 2 && parts[1] == "layout" && r.Method == http.MethodPatch {
		h.patchLayout(w, r, folderKey)
		return
	}
	if len(parts) == 2 && parts[1] == "item-order" && r.Method == http.MethodPatch {
		h.patchItemOrder(w, r, folderKey)
		return
	}
	if len(parts) == 3 && parts[1] == "items" {
		itemID := parts[2]
		switch r.Method {
		case http.MethodDelete:
			h.deleteCategoryItem(w, r, folderKey, itemID)
		case http.MethodPatch:
			h.patchCategoryItem(w, r, folderKey, itemID)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	if len(parts) == 4 && parts[1] == "items" && parts[3] == "editor" && r.Method == http.MethodGet {
		h.itemEditorInfo(w, r, folderKey, parts[2])
		return
	}
	if len(parts) == 4 && parts[1] == "items" && parts[3] == "companion" && r.Method == http.MethodPost {
		h.attachItemCompanion(w, r, folderKey, parts[2])
		return
	}
	if len(parts) == 4 && parts[1] == "items" && parts[3] == "transfer" && r.Method == http.MethodPost {
		h.transferCategoryItem(w, r, folderKey, parts[2])
		return
	}
	if len(parts) == 4 && parts[1] == "items" && parts[3] == "thumbnail" && r.Method == http.MethodPost {
		h.uploadItemThumbnail(w, r, folderKey, parts[2])
		return
	}
	if len(parts) >= 5 && parts[1] == "items" && parts[2] != "" && parts[3] == "upload" && parts[4] == "session" {
		if h.editorAccess(w, r, folderKey) {
			h.handleCategoryUploadSession(w, r, folderKey, owner, parts[2], parts[5:])
		}
		return
	}
	if len(parts) >= 3 && parts[1] == "upload" && parts[2] == "session" {
		h.handleCategoryUploadSession(w, r, folderKey, owner, "", parts[3:])
		return
	}
	if len(parts) == 2 && parts[1] == "view-unlock" && r.Method == http.MethodPost {
		h.unlockCategoryView(w, r, folderKey)
		return
	}
	if len(parts) == 2 && parts[1] == "upload" && r.Method == http.MethodPost {
		h.uploadCategoryItem(w, r, folderKey, owner)
		return
	}
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

func (h *Handler) getCategory(w http.ResponseWriter, r *http.Request, folderKey string) {
	w.Header().Set("Cache-Control", "private, no-store")
	maj, sub, ok := h.store.LookupFolderInCategories(folderKey)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if model.FolderRequiresLogin(maj, sub) && !h.auth.Valid(r) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "forbidden", "requiresAuth": true})
		return
	}
	viewKey, allowed := h.resolveFolderViewAccess(r, folderKey, maj, sub)
	if !allowed {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "forbidden", "requiresPassword": true})
		return
	}
	cat := sub
	items, err := h.store.ReadItems(folderKey)
	if err != nil {
		h.log.Printf("items %s: %v", folderKey, err)
		http.Error(w, "failed to read items", http.StatusInternalServerError)
		return
	}
	itemsSorted := items
	mode := normalizeItemSortBy(cat.ItemSortBy)
	ordering.SortItemsByMode(itemsSorted, mode)
	dtos := make([]model.ItemDTO, 0, len(itemsSorted))
	for _, it := range itemsSorted {
		if itemCanonicalResourceRel(it) == "" {
			continue
		}
		dtos = append(dtos, h.itemToDTO(folderKey, maj, sub, it, viewKey))
	}
	out := model.CategoryDetailResponse{
		ID:         cat.ID,
		Name:       cat.Name,
		FolderKey:  cat.FolderKey,
		Layout:     cat.Layout,
		ItemSortBy: mode,
		Items:      dtos,
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

type unlockCategoryViewBody struct {
	Password string `json:"password"`
	DeviceID string `json:"deviceId"`
}

func (h *Handler) unlockCategoryView(w http.ResponseWriter, r *http.Request, folderKey string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	maj, sub, ok := h.store.LookupFolderInCategories(folderKey)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if model.FolderRequiresLogin(maj, sub) && !h.auth.Valid(r) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "forbidden", "requiresAuth": true})
		return
	}
	if !model.FolderRequiresEncryptedPassword(maj, sub) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "folder is not encrypted"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<14))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req unlockCategoryViewBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	passHash := model.FolderEncryptedPasswordHash(maj, sub)
	password := strings.TrimSpace(req.Password)
	actorKey := h.auth.ViewUnlockActorKey(r, req.DeviceID)
	if actorKey == "" {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "缺少设备标识"})
		return
	}
	if blocked, msg := h.auth.CheckViewPasswordLockout(folderKey, actorKey); blocked {
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": msg})
		return
	}
	if passHash == "" || !model.PasswordHashMatches(passHash, password) {
		if blocked, msg := h.auth.RecordViewPasswordFailure(folderKey, actorKey); blocked {
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": msg})
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "查看密码不正确"})
		return
	}
	h.auth.RecordViewPasswordSuccess(folderKey, actorKey)
	grant, expires := h.auth.CreateViewGrant(folderKey)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"grant":     grant,
		"expiresAt": expires.UTC().Format(time.RFC3339),
	})
}

func (h *Handler) patchLayout(w http.ResponseWriter, r *http.Request, folderKey string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req model.PatchLayoutBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if req.Layout.Mode != "masonry" && req.Layout.Mode != "grid" && req.Layout.Mode != "card" {
		http.Error(w, "layout.mode must be masonry, grid, or card", http.StatusBadRequest)
		return
	}
	col := req.Layout.Columns
	if col != "auto" && col != "1" && col != "2" && col != "3" && col != "4" && col != "5" && col != "6" {
		http.Error(w, "layout.columns invalid", http.StatusBadRequest)
		return
	}
	if req.Layout.PageSize < 0 || req.Layout.PageSize > 150 {
		http.Error(w, "layout.pageSize invalid", http.StatusBadRequest)
		return
	}
	updated, err := h.store.UpdateCategoryLayout(folderKey, req.Layout)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "failed to save", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(updated)
}

func (h *Handler) patchItemOrder(w http.ResponseWriter, r *http.Request, folderKey string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req model.PatchItemOrderBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if err := h.store.UpdateCategoryItemOrder(folderKey, req.OrderedItemIDs, req.MasonryPlacement); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "failed to save", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"itemSortBy": "sort"})
}

func (h *Handler) deleteCategoryItem(w http.ResponseWriter, r *http.Request, folderKey, itemID string) {
	if err := h.store.DeleteCategoryItem(folderKey, itemID); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if errors.Is(err, os.ErrInvalid) {
			http.Error(w, "invalid item id", http.StatusBadRequest)
			return
		}
		h.log.Printf("delete item %s/%s: %v", folderKey, itemID, err)
		http.Error(w, "failed to delete item", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) transferCategoryItem(w http.ResponseWriter, r *http.Request, folderKey, itemID string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	var req model.TransferItemBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	targetFK := strings.TrimSpace(req.TargetFolderKey)
	if targetFK == "" {
		http.Error(w, "targetFolderKey required", http.StatusBadRequest)
		return
	}
	if err := h.store.MoveCategoryItem(folderKey, targetFK, itemID); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if errors.Is(err, os.ErrInvalid) {
			http.Error(w, "invalid transfer", http.StatusBadRequest)
			return
		}
		if errors.Is(err, os.ErrExist) {
			http.Error(w, "target folder has conflicting item", http.StatusConflict)
			return
		}
		h.log.Printf("transfer item %s/%s -> %s: %v", folderKey, itemID, targetFK, err)
		http.Error(w, "failed to transfer item", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) patchCategoryItem(w http.ResponseWriter, r *http.Request, folderKey, itemID string) {
	if !h.editorAccess(w, r, folderKey) {
		return
	}

	var patch store.PatchCategoryItemInput
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			http.Error(w, "invalid multipart form", http.StatusBadRequest)
			return
		}
		if v := strings.TrimSpace(r.FormValue("linkName")); v != "" {
			patch.SetLinkName = true
			patch.LinkName = v
		}
		if _, ok := r.Form["title"]; ok {
			patch.SetTitle = true
			patch.Title = strings.TrimSpace(r.FormValue("title"))
		}
		if raw := r.PostFormValue("tagsJSON"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &patch.Tags); err != nil {
				http.Error(w, "invalid tags", http.StatusBadRequest)
				return
			}
			patch.HasTags = true
		} else if rawTags := strings.TrimSpace(r.FormValue("tags")); rawTags != "" {
			patch.HasTags = true
			for _, part := range strings.Split(rawTags, ",") {
				part = strings.TrimSpace(part)
				if part != "" {
					patch.Tags = append(patch.Tags, part)
				}
			}
		} else if _, ok := r.Form["tags"]; ok {
			patch.HasTags = true
			patch.Tags = nil
		}
		if _, ok := r.PostForm["expectedUpdatedAt"]; ok {
			revision := r.PostFormValue("expectedUpdatedAt")
			patch.ExpectedUpdatedAt = &revision
		}
		saveMode := strings.TrimSpace(strings.ToLower(r.FormValue("saveMode")))
		patch.ReplaceOriginal = saveMode == "replace"
		patch.SaveAsEdited = saveMode != "replace"
		file, fileHeader, err := r.FormFile("file")
		if err == nil {
			defer file.Close()
			patch.File = file
			patch.Filename = fileHeader.Filename
		} else if !errors.Is(err, http.ErrMissingFile) {
			http.Error(w, "invalid file", http.StatusBadRequest)
			return
		}
		if poster, _, err := r.FormFile("poster"); err == nil {
			defer poster.Close()
			patch.Poster = poster
		} else if !errors.Is(err, http.ErrMissingFile) {
			http.Error(w, "invalid poster", http.StatusBadRequest)
			return
		}
		if r.PostFormValue("action") != "" {
			item, src, err := h.store.OpenItemForEdit(folderKey, itemID)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer src.Close()
			if err = prepareEdit(r, &patch, src, item); err != nil {
				if !editorError(w, err) {
					http.Error(w, "invalid edit", http.StatusBadRequest)
				}
				return
			}
		}
	} else {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}
		var req model.PatchItemBody
		if len(body) > 0 {
			if err := json.Unmarshal(body, &req); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
		}
		patch.ExpectedUpdatedAt = req.ExpectedUpdatedAt
		if req.RevertEdited {
			patch.RevertEdited = true
		} else {
			if ln := strings.TrimSpace(req.LinkName); ln != "" {
				patch.SetLinkName = true
				patch.LinkName = ln
			}
			patch.SetTitle = true
			patch.Title = req.Title
			patch.HasTags = true
			patch.Tags = req.Tags
		}
	}

	if !patch.RevertEdited && !patch.SetLinkName && !patch.SetTitle && !patch.HasTags && patch.File == nil && patch.Poster == nil && patch.Render == nil {
		http.Error(w, "nothing to update", http.StatusBadRequest)
		return
	}

	item, err := h.store.PatchCategoryItem(folderKey, itemID, patch)
	if err != nil {
		if itemWriteError(w, r, err) {
			return
		}
		if errors.Is(err, os.ErrInvalid) {
			http.Error(w, "invalid patch", http.StatusBadRequest)
			return
		}
		h.log.Printf("patch item %s/%s: %v", folderKey, itemID, err)
		http.Error(w, "failed to update item", http.StatusInternalServerError)
		return
	}
	out := h.itemDTOForUploadedAsset(folderKey, item)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (h *Handler) itemToDTO(folderKey string, maj model.Category, sub model.Subcategory, it model.Item, viewPass string) model.ItemDTO {
	canonicalRel := itemCanonicalResourceRel(it)
	if canonicalRel == "" {
		return model.ItemDTO{ID: it.ID}
	}
	displayRel := itemDisplayResourceRel(it)
	editedRel := itemEditedResourceRel(it)

	buildURL := func(rel string) string {
		if rel == "" {
			return ""
		}
		u := resourceBasePath(maj, folderKey) + "/" + rel
		if model.FolderRequiresEncryptedPassword(maj, sub) {
			u = withViewKeyParam(u, viewPass)
		}
		return u
	}

	displayURL := buildURL(displayRel)
	originalURL := buildURL(canonicalRel)
	editedURL := buildURL(editedRel)
	shortURL := itemShortURLPath(it)
	if shortURL != "" && model.FolderRequiresEncryptedPassword(maj, sub) {
		shortURL = withViewKeyParam(shortURL, viewPass)
	}

	thumbURL := buildURL(h.store.ItemThumbnailRel(folderKey, it))

	rawURL := ""
	liveVideoURL := ""
	isLivePhoto := false
	if rf := strings.TrimSpace(it.RawFilename); rf != "" {
		rawURL = buildURL(strings.TrimLeft(filepath.ToSlash(rf), "/"))
		if store.IsLiveVideoCompanionExt(filepath.Ext(rf)) {
			isLivePhoto = true
			liveVideoURL = rawURL
		}
	}

	var masonryCol *int
	var masonryRow *int
	if it.MasonryCol > 0 && it.MasonryRow > 0 {
		c := it.MasonryCol - 1
		r := it.MasonryRow - 1
		masonryCol = &c
		masonryRow = &r
	}

	format := itemFormatFromRel(displayRel)
	if format == "" {
		format = itemFormatFromRel(canonicalRel)
	}

	fileSize := h.store.EffectiveItemFileSize(folderKey, it)

	return model.ItemDTO{
		ID:           it.ID,
		Sort:         it.Sort,
		MasonryCol:   masonryCol,
		MasonryRow:   masonryRow,
		UploadedAt:   it.UploadedAt,
		UpdatedAt:    it.UpdatedAt,
		FileSize:     fileSize,
		ShortURL:     shortURL,
		LinkName:     strings.TrimSpace(it.LinkName),
		URL:          displayURL,
		OriginalURL:  originalURL,
		EditedURL:    editedURL,
		UseEdited:    it.UseEdited,
		Format:       format,
		MediaKind:    itemMediaKindFromFormat(format),
		ThumbnailURL: thumbURL,
		GroupID:      it.GroupID,
		RawURL:       rawURL,
		IsLivePhoto:  isLivePhoto,
		LiveVideoURL: liveVideoURL,
		Title:        it.Title,
		Tags:         it.Tags,
	}
}

func (h *Handler) itemDTOForUploadedAsset(folderKey string, item model.Item) model.ItemDTO {
	maj, sub, ok := h.store.LookupFolderInCategories(folderKey)
	if !ok {
		canonicalRel := itemCanonicalResourceRel(item)
		displayRel := itemDisplayResourceRel(item)
		format := itemFormatFromRel(displayRel)
		return model.ItemDTO{
			ID:          item.ID,
			Sort:        item.Sort,
			UploadedAt:  item.UploadedAt,
			UpdatedAt:   item.UpdatedAt,
			FileSize:    h.store.EffectiveItemFileSize(folderKey, item),
			URL:         itemShortPath(folderKey, item),
			LinkName:    strings.TrimSpace(item.LinkName),
			OriginalURL: "/resource/" + folderKey + "/" + canonicalRel,
			UseEdited:   item.UseEdited,
			Format:      format,
			MediaKind:   itemMediaKindFromFormat(format),
			Title:       item.Title,
			Tags:        item.Tags,
		}
	}
	return h.itemToDTO(folderKey, maj, sub, item, "")
}

func (h *Handler) uploadCategoryItem(w http.ResponseWriter, r *http.Request, folderKey, owner string) {
	w.Header().Set("Cache-Control", "no-store")
	if _, _, ok := h.store.LookupFolderInCategories(folderKey); !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}
	file, fileHeader, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file is required", http.StatusBadRequest)
		return
	}
	defer file.Close()
	var rawFile io.ReadCloser
	var rawHeaderFilename string
	if rf, rh, rawErr := r.FormFile("rawFile"); rawErr == nil {
		rawFile = rf
		rawHeaderFilename = rh.Filename
		defer rawFile.Close()
	}
	item, err := h.store.SaveDirectUpload(folderKey, fileHeader.Filename, file, rawHeaderFilename, rawFile, store.UploadIdentity{Owner: owner, Key: r.FormValue("deliveryKey")})
	if err != nil {
		if uploadStateError(w, r, err) {
			return
		}
		h.log.Printf("upload item %s: %v", folderKey, err)
		http.Error(w, "failed to upload file", http.StatusInternalServerError)
		return
	}
	out := h.itemDTOForUploadedAsset(folderKey, item)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (h *Handler) uploadItemThumbnail(w http.ResponseWriter, r *http.Request, folderKey, itemID string) {
	if _, _, ok := h.store.LookupFolderInCategories(folderKey); !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}
	poster, _, err := r.FormFile("poster")
	if err != nil {
		http.Error(w, "poster is required", http.StatusBadRequest)
		return
	}
	defer poster.Close()
	patch := store.PatchCategoryItemInput{Poster: poster}
	// A slow browser-generated poster must not replace a newer edit's cover.
	if _, ok := r.PostForm["expectedUpdatedAt"]; ok {
		revision := r.PostFormValue("expectedUpdatedAt")
		patch.ExpectedUpdatedAt = &revision
	}
	item, err := h.store.PatchCategoryItem(folderKey, itemID, patch)
	if err != nil {
		if editorError(w, err) {
			return
		}
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if isStorageQuotaErr(err) {
			storageQuotaHTTPError(w)
			return
		}
		if errors.Is(err, os.ErrInvalid) {
			http.Error(w, "invalid thumbnail or unsupported item", http.StatusBadRequest)
			return
		}
		h.log.Printf("upload thumbnail %s/%s: %v", folderKey, itemID, err)
		http.Error(w, "failed to save thumbnail", http.StatusInternalServerError)
		return
	}
	out := h.itemDTOForUploadedAsset(folderKey, item)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (h *Handler) attachItemCompanion(w http.ResponseWriter, r *http.Request, folderKey, itemID string) {
	if _, _, ok := h.store.LookupFolderInCategories(folderKey); !ok {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}
	raw, rawHeader, err := r.FormFile("rawFile")
	if err != nil {
		http.Error(w, "rawFile is required", http.StatusBadRequest)
		return
	}
	defer raw.Close()
	item, err := h.store.AttachItemCompanionRaw(folderKey, itemID, rawHeader.Filename, raw)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if isStorageQuotaErr(err) {
			storageQuotaHTTPError(w)
			return
		}
		if errors.Is(err, os.ErrInvalid) {
			http.Error(w, "invalid companion file", http.StatusBadRequest)
			return
		}
		h.log.Printf("attach companion %s/%s: %v", folderKey, itemID, err)
		http.Error(w, "failed to attach companion", http.StatusInternalServerError)
		return
	}
	out := h.itemDTOForUploadedAsset(folderKey, item)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func itemWriteError(w http.ResponseWriter, r *http.Request, err error) bool {
	if editorError(w, err) {
		return true
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		http.NotFound(w, r)
	case isStorageQuotaErr(err):
		storageQuotaHTTPError(w)
	case errors.Is(err, os.ErrExist):
		http.Error(w, "link name already exists", http.StatusConflict)
	default:
		return false
	}
	return true
}

func uploadStateError(w http.ResponseWriter, r *http.Request, err error) bool {
	if itemWriteError(w, r, err) {
		return true
	}
	switch {
	case errors.Is(err, store.ErrUploadRetired):
		http.Error(w, "upload no longer available", http.StatusGone)
	case errors.Is(err, store.ErrUploadFinalizing):
		http.Error(w, "upload in progress", http.StatusConflict)
	case errors.Is(err, os.ErrInvalid):
		http.Error(w, "invalid upload", http.StatusBadRequest)
	default:
		return false
	}
	return true
}

func (h *Handler) handleCategoryUploadSession(w http.ResponseWriter, r *http.Request, folderKey, owner, itemID string, parts []string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if len(parts) > 0 {
		item, sum, err := h.store.UploadStateFor(parts[0], folderKey, owner, itemID)
		if err != nil {
			if !uploadStateError(w, r, err) {
				http.Error(w, "failed to load upload status", http.StatusInternalServerError)
			}
			return
		}
		if item.ID != "" {
			dto := h.itemDTOForUploadedAsset(folderKey, item)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			switch {
			case len(parts) == 1 && r.Method == http.MethodGet:
				_ = json.NewEncoder(w).Encode(map[string]any{"completed": dto})
			case len(parts) == 2 && parts[1] == "complete" && r.Method == http.MethodPost:
				_ = json.NewEncoder(w).Encode(struct {
					model.ItemDTO
					Sha256 string `json:"sha256,omitempty"`
				}{dto, sum})
			default:
				http.Error(w, "upload already completed", http.StatusConflict)
			}
			return
		}
	}
	switch {
	case len(parts) == 0 && r.Method == http.MethodPost:
		h.uploadSessionCreate(w, r, folderKey, owner, itemID)
	case len(parts) == 1 && r.Method == http.MethodGet:
		h.uploadSessionStatus(w, r, folderKey, parts[0])
	case len(parts) == 1 && r.Method == http.MethodDelete:
		h.uploadSessionDelete(w, r, folderKey, parts[0])
	case len(parts) == 2 && parts[1] == "complete" && r.Method == http.MethodPost:
		h.uploadSessionComplete(w, r, folderKey, parts[0], itemID)
	case len(parts) == 3 && parts[1] == "chunk" && r.Method == http.MethodPut:
		idx, err := strconv.Atoi(parts[2])
		if err != nil || idx < 0 {
			http.Error(w, "bad chunk index", http.StatusBadRequest)
			return
		}
		h.uploadSessionChunkPut(w, r, folderKey, parts[0], idx)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

type uploadDestination struct {
	ExpectedUpdatedAt *string `json:"expectedUpdatedAt"`
	SaveMode          string  `json:"saveMode"`
}

func (d uploadDestination) target(itemID string) (store.UploadTarget, bool) {
	if itemID == "" {
		return store.UploadTarget{}, d.ExpectedUpdatedAt == nil && d.SaveMode == ""
	}
	if d.ExpectedUpdatedAt == nil || (d.SaveMode != "replace" && d.SaveMode != "edit") {
		return store.UploadTarget{}, false
	}
	return store.UploadTarget{ItemID: itemID, ExpectedUpdatedAt: *d.ExpectedUpdatedAt, SaveMode: d.SaveMode}, true
}

func (h *Handler) uploadSessionCreate(w http.ResponseWriter, r *http.Request, folderKey, owner, itemID string) {
	if _, _, ok := h.store.LookupFolderInCategories(folderKey); !ok {
		http.NotFound(w, r)
		return
	}
	var body struct {
		store.UploadRequest
		uploadDestination
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	fn := strings.TrimSpace(body.Filename)
	if fn == "" || body.Size <= 0 {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	target, ok := body.target(itemID)
	if !ok {
		http.Error(w, "invalid upload destination", http.StatusBadRequest)
		return
	}
	body.Target = target
	id, chunk, err := h.store.StartUpload(folderKey, body.UploadRequest, store.UploadIdentity{Owner: owner, Key: body.Key})
	if err != nil {
		if uploadStateError(w, r, err) {
			return
		}
		h.log.Printf("upload session create %s: %v", folderKey, err)
		http.Error(w, "failed to create session", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"uploadId":  id,
		"chunkSize": chunk,
	})
}

func (h *Handler) uploadSessionStatus(w http.ResponseWriter, r *http.Request, folderKey, sessionID string) {
	st, err := h.store.UploadSessionGetStatus(sessionID, folderKey)
	if err != nil {
		if uploadStateError(w, r, err) {
			return
		}
		h.log.Printf("upload session status %s: %v", sessionID, err)
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(st)
}

func (h *Handler) uploadSessionDelete(w http.ResponseWriter, r *http.Request, folderKey, sessionID string) {
	if err := h.store.DeleteUploadSession(sessionID, folderKey); err != nil {
		if errors.Is(err, store.ErrUploadFinalizing) {
			http.Error(w, "upload finalizing", http.StatusConflict)
			return
		}
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		h.log.Printf("upload session delete %s: %v", sessionID, err)
		http.Error(w, "failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) uploadSessionChunkPut(w http.ResponseWriter, r *http.Request, folderKey, sessionID string, index int) {
	const maxChunk = (16 << 20) + (64 << 10)
	body := http.MaxBytesReader(w, r.Body, maxChunk)
	if err := h.store.WriteCheckedChunk(sessionID, folderKey, index, body, r.Header.Get("X-Chunk-SHA256")); err != nil {
		if errors.Is(err, store.ErrUploadHashMismatch) {
			http.Error(w, "chunk checksum mismatch", http.StatusUnprocessableEntity)
			return
		}
		if errors.Is(err, store.ErrUploadFinalizing) {
			http.Error(w, "upload finalizing", http.StatusConflict)
			return
		}
		if errors.Is(err, os.ErrNotExist) {
			http.NotFound(w, r)
			return
		}
		if errors.Is(err, store.ErrUploadBadChunk) {
			http.Error(w, "invalid chunk", http.StatusBadRequest)
			return
		}
		h.log.Printf("upload chunk %s %d: %v", sessionID, index, err)
		http.Error(w, "failed to save chunk", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type uploadSessionCompleteBody struct {
	uploadDestination
	Fields      *store.UploadEditFields `json:"fields,omitempty"`
	PartsSHA256 string                  `json:"partsSha256"`
	Sha256      string                  `json:"sha256,omitempty"`
}

func (h *Handler) uploadSessionComplete(w http.ResponseWriter, r *http.Request, folderKey, sessionID, itemID string) {
	var opt uploadSessionCompleteBody
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&opt); err != nil && !errors.Is(err, io.EOF) {
			http.Error(w, "invalid checksum request", http.StatusBadRequest)
			return
		}
	}
	target, ok := opt.target(itemID)
	if !ok || (itemID == "") != (opt.Fields == nil) {
		http.Error(w, "invalid upload destination", http.StatusBadRequest)
		return
	}
	item, sum, err := h.store.FinishUpload(sessionID, folderKey, strings.TrimSpace(opt.Sha256), opt.PartsSHA256, target, opt.Fields)
	if err != nil {
		if uploadStateError(w, r, err) {
			return
		}
		if errors.Is(err, store.ErrUploadBadChunk) || errors.Is(err, store.ErrUploadHashMismatch) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		h.log.Printf("upload complete %s: %v", sessionID, err)
		http.Error(w, "failed to finalize upload", http.StatusInternalServerError)
		return
	}
	dto := h.itemDTOForUploadedAsset(folderKey, item)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(struct {
		model.ItemDTO
		Sha256 string `json:"sha256,omitempty"`
	}{ItemDTO: dto, Sha256: sum})
}

func (h *Handler) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	tok := h.auth.TokenFromRequest(r)
	h.auth.Invalidate(tok)
	h.auth.ClearSessionCookie(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"authenticated": false})
}

func (h *Handler) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	doc, _ := h.store.ReadAvatarDefaults()
	user, expiry, nextCheck := h.auth.DuoYuSession(r)
	out := map[string]any{
		"authenticated":  user != nil,
		"user":           user,
		"authConfigured": h.auth.DuoYu.Ready(),
		"loginProvider":  "duoyu",
	}
	if user != nil {
		out["expiresInMs"] = time.Until(expiry).Milliseconds()
		out["recheckInMs"] = max(0, time.Until(nextCheck).Milliseconds())
	}
	if h.auth.DuoYu.Ready() {
		out["accountCenter"] = h.auth.DuoYu.Issuer + "/#/account/profile"
	}
	if g := strings.TrimSpace(doc.GuestAvatarURL); g != "" {
		out["guestAvatarUrl"] = g
	}
	if f := strings.TrimSpace(doc.LoggedInFallbackAvatarURL); f != "" {
		out["loggedInFallbackAvatarUrl"] = f
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (h *Handler) handleAuthMeGet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	user, _, _ := h.auth.DuoYuSession(r)
	_ = json.NewEncoder(w).Encode(map[string]any{"authenticated": user != nil, "authConfigured": h.auth.DuoYu.Ready(), "user": user})
}

func (h *Handler) requirePermission(w http.ResponseWriter, r *http.Request, perm string) (*model.Account, bool) {
	user, _, _ := h.auth.DuoYuSession(r)
	if user == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return nil, false
	}
	if !slices.Contains(user.Permissions, perm) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}
	return user, true
}

type categoriesVisibilityBody struct {
	Patches []store.CategoryVisibilityPatch `json:"patches"`
}

type categoriesNameBody struct {
	Patches []store.CategoryNamePatch `json:"patches"`
}

type categoriesFolderKeyBody struct {
	Patches []store.CategoryFolderKeyPatch `json:"patches"`
}

type categoriesSubMajorBody struct {
	Patches []store.CategorySubMajorPatch `json:"patches"`
}

type categoriesNavOrderBody struct {
	PrimaryMajorIds []int                 `json:"primaryMajorIds,omitempty"`
	SubOrders       []store.SubOrderPatch `json:"subOrders,omitempty"`
}

func folderKeysForVisibilityPasswordPatch(doc *model.CategoriesDoc, p store.CategoryVisibilityPatch) []string {
	switch p.Scope {
	case "sub":
		if p.SubID == nil {
			return nil
		}
		for i := range doc.Categories {
			if doc.Categories[i].ID != p.MajorID {
				continue
			}
			for j := range doc.Categories[i].Subcategories {
				sub := doc.Categories[i].Subcategories[j]
				if sub.ID != *p.SubID {
					continue
				}
				fk := strings.TrimSpace(sub.FolderKey)
				if fk == "" {
					return nil
				}
				return []string{fk}
			}
			return nil
		}
	case "major":
		for i := range doc.Categories {
			if doc.Categories[i].ID != p.MajorID {
				continue
			}
			var keys []string
			for j := range doc.Categories[i].Subcategories {
				fk := strings.TrimSpace(doc.Categories[i].Subcategories[j].FolderKey)
				if fk != "" {
					keys = append(keys, fk)
				}
			}
			return keys
		}
	}
	return nil
}

func (h *Handler) handleCategoriesVisibilityPatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req categoriesVisibilityBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if err := h.store.PatchCategoriesVisibility(req.Patches); err != nil {
		if errors.Is(err, store.ErrCategoryVisibilityNotFound) {
			http.Error(w, "目标分类不存在", http.StatusBadRequest)
			return
		}
		if errors.Is(err, store.ErrCategoryEncryptedPasswordRequired) {
			http.Error(w, "加密目录必须设置查看密码", http.StatusBadRequest)
			return
		}
		if errors.Is(err, store.ErrCategoryEncryptedPasswordTooShort) {
			http.Error(w, "查看密码至少 4 位", http.StatusBadRequest)
			return
		}
		http.Error(w, "failed to save", http.StatusInternalServerError)
		return
	}
	doc, err := h.store.ReadCategories()
	if err != nil {
		http.Error(w, "saved but failed to read back", http.StatusInternalServerError)
		return
	}
	for _, p := range req.Patches {
		if p.EncryptedPassword == nil {
			continue
		}
		for _, fk := range folderKeysForVisibilityPasswordPatch(doc, p) {
			h.auth.InvalidateViewGrantsForFolder(fk)
		}
	}
	cats := slices.Clone(doc.Categories)
	ordering.SortCategoriesInPlace(cats)
	for i := range cats {
		subs := slices.Clone(cats[i].Subcategories)
		ordering.SortSubcategoriesInPlace(subs)
		cats[i].Subcategories = subs
	}
	out := *doc
	out.Categories = cats
	_ = json.NewEncoder(w).Encode(&out)
}

func (h *Handler) handleCategoriesNamePatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req categoriesNameBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if err := h.store.PatchCategoryNames(req.Patches); err != nil {
		if errors.Is(err, store.ErrCategoryNameTargetNotFound) {
			http.Error(w, "目标分类不存在", http.StatusBadRequest)
			return
		}
		if errors.Is(err, store.ErrCategoryNameEmpty) {
			http.Error(w, "名称不能为空", http.StatusBadRequest)
			return
		}
		http.Error(w, "failed to save", http.StatusInternalServerError)
		return
	}
	doc, err := h.store.ReadCategories()
	if err != nil {
		http.Error(w, "saved but failed to read back", http.StatusInternalServerError)
		return
	}
	h.writeSortedCategoriesJSON(w, doc)
}

func (h *Handler) handleCategoriesFolderKeyPatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req categoriesFolderKeyBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if err := h.store.PatchCategoryFolderKeys(req.Patches); err != nil {
		switch {
		case errors.Is(err, store.ErrCategoryFolderKeyTargetNotFound):
			http.Error(w, "目标分类不存在", http.StatusBadRequest)
			return
		case errors.Is(err, store.ErrCategoryFolderKeyEmpty):
			http.Error(w, "目录键不能为空", http.StatusBadRequest)
			return
		case errors.Is(err, store.ErrCategoryFolderKeyInvalid):
			http.Error(w, "目录键仅支持英文和下划线", http.StatusBadRequest)
			return
		case errors.Is(err, store.ErrCategoryFolderKeyTaken):
			http.Error(w, "目录键已存在", http.StatusBadRequest)
			return
		default:
			http.Error(w, "failed to save", http.StatusInternalServerError)
			return
		}
	}
	doc, err := h.store.ReadCategories()
	if err != nil {
		http.Error(w, "saved but failed to read back", http.StatusInternalServerError)
		return
	}
	h.writeSortedCategoriesJSON(w, doc)
}

func (h *Handler) handleCategoriesSubMajorPatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req categoriesSubMajorBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if err := h.store.PatchCategorySubMajors(req.Patches); err != nil {
		switch {
		case errors.Is(err, store.ErrCategorySubMajorInvalid):
			http.Error(w, "无效的所属导航", http.StatusBadRequest)
			return
		case errors.Is(err, store.ErrCategorySubMajorTargetNotFound):
			http.Error(w, "目标分类不存在", http.StatusBadRequest)
			return
		default:
			http.Error(w, "failed to save", http.StatusInternalServerError)
			return
		}
	}
	doc, err := h.store.ReadCategories()
	if err != nil {
		http.Error(w, "saved but failed to read back", http.StatusInternalServerError)
		return
	}
	h.writeSortedCategoriesJSON(w, doc)
}

func (h *Handler) handleCategoriesNavOrderPatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req categoriesNavOrderBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if err := h.store.PatchCategoriesNavOrder(req.PrimaryMajorIds, req.SubOrders); err != nil {
		if errors.Is(err, store.ErrCategoryNavOrderInvalid) {
			http.Error(w, "invalid nav order", http.StatusBadRequest)
			return
		}
		http.Error(w, "failed to save", http.StatusInternalServerError)
		return
	}
	doc, err := h.store.ReadCategories()
	if err != nil {
		http.Error(w, "saved but failed to read back", http.StatusInternalServerError)
		return
	}
	h.writeSortedCategoriesJSON(w, doc)
}

type createCategoryMajorBody struct {
	MajorName string `json:"majorName"`
	SubName   string `json:"subName"`
	FolderKey string `json:"folderKey"`
	Public    bool   `json:"public"`
}

type createCategorySubBody struct {
	MajorID   int    `json:"majorId"`
	Name      string `json:"name"`
	FolderKey string `json:"folderKey"`
	Public    bool   `json:"public"`
}

func (h *Handler) writeSortedCategoriesJSON(w http.ResponseWriter, doc *model.CategoriesDoc) {
	cats := slices.Clone(doc.Categories)
	ordering.SortCategoriesInPlace(cats)
	for i := range cats {
		subs := slices.Clone(cats[i].Subcategories)
		ordering.SortSubcategoriesInPlace(subs)
		cats[i].Subcategories = subs
	}
	out := *doc
	out.Categories = cats
	_ = json.NewEncoder(w).Encode(&out)
}

func (h *Handler) handleCategoriesCreateMajor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req createCategoryMajorBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	doc, err := h.store.CreateCategoryMajor(req.MajorName, req.SubName, req.FolderKey, req.Public)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrFolderKeyTaken):
			http.Error(w, "folderKey 已存在", http.StatusBadRequest)
		case errors.Is(err, store.ErrFolderKeyInvalid):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			if strings.Contains(err.Error(), "name required") {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			h.log.Printf("create major category: %v", err)
			http.Error(w, "failed to save", http.StatusInternalServerError)
		}
		return
	}
	h.writeSortedCategoriesJSON(w, doc)
}

func (h *Handler) handleCategoriesCreateSub(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req createCategorySubBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	doc, err := h.store.CreateCategorySub(req.MajorID, req.Name, req.FolderKey, req.Public)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrMajorNotFound):
			http.Error(w, "大分类不存在", http.StatusBadRequest)
		case errors.Is(err, store.ErrFolderKeyTaken):
			http.Error(w, "folderKey 已存在", http.StatusBadRequest)
		case errors.Is(err, store.ErrFolderKeyInvalid):
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			if strings.Contains(err.Error(), "name required") || strings.Contains(err.Error(), "folderKey invalid") {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			h.log.Printf("create sub category: %v", err)
			http.Error(w, "failed to save", http.StatusInternalServerError)
		}
		return
	}
	h.writeSortedCategoriesJSON(w, doc)
}

type deleteCategoryMajorBody struct {
	MajorID int `json:"majorId"`
}

type deleteCategorySubBody struct {
	MajorID int `json:"majorId"`
	SubID   int `json:"subId"`
}

func (h *Handler) writeCategoriesDeleteResponse(w http.ResponseWriter, doc *model.CategoriesDoc, trashedItems int) {
	cats := slices.Clone(doc.Categories)
	ordering.SortCategoriesInPlace(cats)
	for i := range cats {
		subs := slices.Clone(cats[i].Subcategories)
		ordering.SortSubcategoriesInPlace(subs)
		cats[i].Subcategories = subs
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"version":      doc.Version,
		"categories":   cats,
		"trashedItems": trashedItems,
	})
}

func (h *Handler) handleCategoriesDeleteMajor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req deleteCategoryMajorBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	doc, trashed, err := h.store.DeleteCategoryMajor(req.MajorID)
	if err != nil {
		if errors.Is(err, store.ErrCategoryDeleteTargetNotFound) {
			http.Error(w, "目标分类不存在", http.StatusBadRequest)
			return
		}
		h.log.Printf("delete major category: %v", err)
		http.Error(w, "failed to delete", http.StatusInternalServerError)
		return
	}
	h.writeCategoriesDeleteResponse(w, doc, trashed)
}

func (h *Handler) handleCategoriesDeleteSub(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if _, ok := h.requirePermission(w, r, "manage_layout"); !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var req deleteCategorySubBody
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	doc, trashed, err := h.store.DeleteCategorySub(req.MajorID, req.SubID)
	if err != nil {
		if errors.Is(err, store.ErrCategoryDeleteTargetNotFound) {
			http.Error(w, "目标分类不存在", http.StatusBadRequest)
			return
		}
		h.log.Printf("delete sub category: %v", err)
		http.Error(w, "failed to delete", http.StatusInternalServerError)
		return
	}
	h.writeCategoriesDeleteResponse(w, doc, trashed)
}
