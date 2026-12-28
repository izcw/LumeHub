package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"lumehub/internal/editor"
	"lumehub/internal/model"
	"lumehub/internal/store"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type editorInfo struct {
	MediaUnsupported bool               `json:"mediaUnsupported,omitempty"`
	UpdatedAt        string             `json:"updatedAt"`
	MediaOutput      string             `json:"mediaOutput,omitempty"`
	Entries          []editor.Entry     `json:"entries,omitempty"`
	Office           *editor.OfficePage `json:"office,omitempty"`
}

func (h *Handler) editorAccess(w http.ResponseWriter, r *http.Request, key string) bool {
	maj, sub, ok := h.store.LookupFolderInCategories(key)
	if !ok {
		http.NotFound(w, r)
		return false
	}
	if _, ok := h.resolveFolderViewAccess(r, key, maj, sub); !ok {
		http.Error(w, "gallery access expired", http.StatusForbidden)
		return false
	}
	return true
}

// Called only after manage_layout has been verified by handleCategoryPath.
func (h *Handler) itemEditorInfo(w http.ResponseWriter, r *http.Request, key, id string) {
	if !h.editorAccess(w, r, key) {
		return
	}
	it, src, err := h.store.OpenItemForEdit(key, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer src.Close()
	info := editorInfo{UpdatedAt: it.UpdatedAt, MediaOutput: editor.MediaOutput(src.Name()), MediaUnsupported: !editor.SupportsMedia(src.Name())}
	if editor.IsOffice(src.Name()) {
		info.Office, err = editor.ReadOffice(r.Context(), src, r.URL.Query().Get("cursor"), r.URL.Query().Get("find"))
		if err != nil {
			http.Error(w, "unsupported document", http.StatusUnprocessableEntity)
			return
		}
	}
	if strings.EqualFold(filepath.Ext(src.Name()), ".zip") {
		info.Entries, err = editor.ListZIP(src)
		if err != nil {
			http.Error(w, "unsupported archive", http.StatusUnprocessableEntity)
			return
		}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(info)
}

type editAction struct {
	Clip    *editor.Clip        `json:"clip,omitempty"`
	Archive *editor.ArchiveEdit `json:"archive,omitempty"`
	Office  *editor.OfficeEdit  `json:"office,omitempty"`
}

// Bind a generated file to the same source revision seen in the editor. The
// caller retains the source handle until rendering and publication complete.
func prepareEdit(r *http.Request, patch *store.PatchCategoryItemInput, src *os.File, it model.Item) error {
	if patch.ExpectedUpdatedAt == nil || patch.ReplaceOriginal || patch.File != nil {
		return os.ErrInvalid
	}
	if it.UpdatedAt != *patch.ExpectedUpdatedAt {
		return store.ErrItemChanged
	}
	var action editAction
	decoder := json.NewDecoder(strings.NewReader(r.PostFormValue("action")))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&action) != nil || decoder.Decode(new(any)) != io.EOF {
		return os.ErrInvalid
	}
	if action.Office != nil {
		if action.Clip != nil || action.Archive != nil || patch.Poster != nil || !editor.IsOffice(src.Name()) {
			return os.ErrInvalid
		}
		patch.SaveAsEdited = true
		patch.Filename = "edited" + filepath.Ext(src.Name())
		patch.Render = func(dst string) error { return action.Office.Render(r.Context(), src, dst) }
		return nil
	}
	if (action.Clip == nil) == (action.Archive == nil) {
		return os.ErrInvalid
	}
	patch.SaveAsEdited = true
	if action.Clip != nil {
		if !editor.SupportsMedia(src.Name()) {
			return os.ErrInvalid
		}
		output := editor.MediaOutput(src.Name())
		if output == "" {
			return editor.ErrMediaUnavailable
		}
		patch.Filename = "edited." + output
		patch.Render = func(dst string) error { return action.Clip.Render(r.Context(), src, dst) }
		return nil
	}
	if !strings.EqualFold(filepath.Ext(src.Name()), ".zip") || patch.Poster != nil {
		return os.ErrInvalid
	}
	patch.Filename = "edited.zip"
	patch.Render = func(dst string) error {
		headers := r.MultipartForm.File["addition"]
		files := make([]editor.Addition, len(headers))
		for i, header := range headers {
			files[i] = func() (io.ReadCloser, error) { return header.Open() }
		}
		return action.Archive.Render(r.Context(), src, dst, files)
	}
	return nil
}

func editorError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, store.ErrItemChanged):
		http.Error(w, "resource changed", http.StatusPreconditionFailed)
	case errors.Is(err, editor.ErrMediaUnavailable):
		http.Error(w, "media encoder unavailable", http.StatusNotImplemented)
	case errors.Is(err, editor.ErrBusy):
		http.Error(w, "media encoder busy", http.StatusTooManyRequests)
	case errors.Is(err, editor.ErrMediaFailed), errors.Is(err, context.DeadlineExceeded):
		http.Error(w, "failed to render clip", http.StatusUnprocessableEntity)
	case errors.Is(err, editor.ErrOffice):
		http.Error(w, "invalid document edit", http.StatusUnprocessableEntity)
	case errors.Is(err, editor.ErrArchive), errors.Is(err, editor.ErrDuplicate):
		http.Error(w, "invalid archive entries", http.StatusUnprocessableEntity)
	default:
		return false
	}
	return true
}
