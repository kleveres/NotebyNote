package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/kleveres/NotebyNote/backend/internal/core"
	folderstore "github.com/kleveres/NotebyNote/backend/internal/store/folder"
)

type folderRequest struct {
	Name string `json:"name"`
}

type folderResponse struct {
	ID        int64  `json:"id"`
	OwnerID   int64  `json:"ownerId"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

func toFolderResponse(f core.Folder) folderResponse {
	return folderResponse{ID: f.ID, OwnerID: f.OwnerID, Name: f.Name, CreatedAt: f.CreatedAt.Format("2006-01-02T15:04:05Z07:00")}
}

func (r *Router) handleListFolders(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	folders, err := r.folders.List(req.Context(), *user)
	if err != nil {
		writeServiceError(w, req, r.log, err)
		return
	}
	resp := make([]folderResponse, 0, len(folders))
	for _, f := range folders {
		resp = append(resp, toFolderResponse(f))
	}
	writeJSON(w, http.StatusOK, resp)
}

func (r *Router) handleCreateFolder(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	var body folderRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}
	folder, err := r.folders.Create(req.Context(), *user, body.Name)
	if err != nil {
		r.writeFolderError(w, req, err)
		return
	}
	writeJSON(w, http.StatusCreated, toFolderResponse(folder))
}

func (r *Router) handleRenameFolder(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный id папки")
		return
	}
	var body folderRequest
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Некорректный JSON")
		return
	}

	folder, err := r.folders.Rename(req.Context(), *user, id, body.Name)
	if err != nil {
		r.writeFolderError(w, req, err)
		return
	}
	writeJSON(w, http.StatusOK, toFolderResponse(folder))
}

func (r *Router) handleDeleteFolder(w http.ResponseWriter, req *http.Request) {
	user := currentUser(req)
	id, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный id папки")
		return
	}
	if err := r.folders.Delete(req.Context(), *user, id); err != nil {
		r.writeFolderError(w, req, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeFolderError переводит ошибки папок в HTTP-ответы.
func (r *Router) writeFolderError(w http.ResponseWriter, req *http.Request, err error) {
	if errors.Is(err, folderstore.ErrNameTaken) {
		writeError(w, http.StatusConflict, "name_taken", "Папка с таким именем уже существует")
		return
	}
	writeServiceError(w, req, r.log, err)
}
