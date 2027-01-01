package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kazempour-dev/rozaneh/internal/backup"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/importer"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Backups are the copies on the server and the plan for new ones.
type Backups struct {
	Files []backup.File `json:"files"`
	Daily bool          `json:"daily"`
	Keep  int           `json:"keep"`
	// Protected is true when a password for scheduled backups is set.
	Protected bool `json:"protected"`
}

// Versions is what the panel knows about updates.
type Versions struct {
	Current  string         `json:"current"`
	Previous string         `json:"previous,omitempty"`
	Latest   string         `json:"latest,omitempty"`
	Check    bool           `json:"check"`
	Status   release.Status `json:"status"`
}

type latestVersion struct {
	sync.Mutex
	version string
}

func (l *latestVersion) newer() string {
	l.Lock()
	defer l.Unlock()
	if l.version != "" && release.Newer(l.version, release.Version) {
		return l.version
	}
	return ""
}

// Latest returns a newer version, if one is known.
func (a *API) Latest() string { return a.latest.newer() }

// CheckForUpdate asks for the newest version once.
func (a *API) CheckForUpdate(ctx context.Context) error {
	version, err := a.Source.Latest(ctx)
	if err != nil {
		return err
	}
	a.latest.Lock()
	a.latest.version = version
	a.latest.Unlock()
	return nil
}

// ImportPreview shows what an import will take, before anything changes.
type ImportPreview struct {
	ID    string          `json:"id"`
	Users []importer.User `json:"users"`
}

type pendingImports struct {
	sync.Mutex
	id    string
	users []importer.User
}

type (
	backupPassword struct {
		Body struct {
			Password string `json:"password" maxLength:"1000"`
		}
	}
	backupPlan struct {
		Body struct {
			Daily bool `json:"daily"`
			Keep  int  `json:"keep" minimum:"1" maximum:"100"`
			// Password stays the same when it is left out.
			Password string `json:"password,omitempty" maxLength:"1000"`
		}
	}
	confirmImport struct {
		Body struct {
			ID     string `json:"id"`
			Bundle string `json:"bundle"`
		}
	}
	imported struct {
		Added int `json:"added"`
	}
	toVersion struct {
		Body struct {
			Version string `json:"version" maxLength:"40"`
		}
	}
	auditQuery struct {
		Limit int `query:"limit" minimum:"1" maximum:"1000" default:"200"`
	}
)

// BackupDir is where backups lie.
func (a *API) BackupDir() string { return filepath.Join(a.Dir, "backups") }

func (a *API) backups() (Backups, error) {
	files, err := backup.Files(a.BackupDir())
	plan := a.Core.State().Backup
	return Backups{Files: files, Daily: plan.Daily, Keep: plan.Keep, Protected: plan.Password != ""}, err
}

// send brings a new backup out of the server, when the owner wants that. Telegram may need minutes for it.
func (a *API) send(ctx context.Context, file backup.File) {
	go func() { _ = a.Bot.SendBackup(context.WithoutCancel(ctx), filepath.Join(a.BackupDir(), file.Name)) }()
}

func (a *API) careOperations(h huma.API) {
	register(h, admin, http.MethodGet, "/backups", "listBackups", func(context.Context, *none) (*body[Backups], error) { return reply(a.backups()) })
	register(h, person, http.MethodPost, "/backups", "makeBackup", func(ctx context.Context, in *backupPassword) (*body[backup.File], error) {
		file, err := backup.Save(ctx, a.BackupDir(), a.Core.State().Backup.Keep, a.Core.Store, a.Key, release.Version, in.Body.Password)
		if err == nil {
			a.audit(ctx, "backup", file.Name)
			a.send(ctx, file)
		}
		return reply(file, err)
	})
	register(h, person, http.MethodPut, "/backups/plan", "planBackups", func(ctx context.Context, in *backupPlan) (*none, error) {
		plan := core.BackupPlan{Daily: in.Body.Daily, Keep: in.Body.Keep, Password: in.Body.Password}
		if plan.Password == "" {
			plan.Password = a.Core.State().Backup.Password
		}
		if plan.Daily && len([]rune(plan.Password)) < 12 {
			return nil, backup.ErrShort
		}
		return a.done(ctx, "backupPlan", "", a.Core.SetBackupPlan(ctx, plan))
	})
	register(h, admin, http.MethodPost, "/import/confirm", "confirmImport", func(ctx context.Context, in *confirmImport) (*body[imported], error) {
		added, err := a.takeImport(ctx, in.Body.ID, in.Body.Bundle)
		if err == nil {
			a.audit(ctx, "import", "")
		}
		return reply(imported{added}, err)
	})
	register(h, read, http.MethodGet, "/audit", "getAudit", func(ctx context.Context, in *auditQuery) (*body[[]store.AuditEntry], error) {
		return reply(a.Core.Store.AuditLog(ctx, in.Limit))
	})
	register(h, read, http.MethodGet, "/versions", "getVersions", func(ctx context.Context, _ *none) (*body[Versions], error) {
		status, err := a.Core.UpdateStatus(ctx)
		return reply(Versions{
			Current: release.Version, Previous: release.Previous(), Latest: a.latest.newer(), Check: a.Core.State().UpdateCheck, Status: status,
		}, err)
	})
	register(h, admin, http.MethodPost, "/versions/check", "checkForUpdate", func(ctx context.Context, _ *none) (*none, error) {
		return &none{}, a.CheckForUpdate(ctx)
	})
	register(h, admin, http.MethodPut, "/versions/check", "setUpdateCheck", func(ctx context.Context, in *onOff) (*none, error) {
		return a.done(ctx, onAction("updateCheck", in.Body.On), "", a.Core.SetUpdateCheck(ctx, in.Body.On))
	})
	register(h, person, http.MethodPost, "/versions/update", "update", func(ctx context.Context, in *toVersion) (*none, error) {
		return a.done(ctx, "update", in.Body.Version, a.Core.Update(ctx, in.Body.Version))
	})
	register(h, person, http.MethodPost, "/versions/rollback", "rollback", func(ctx context.Context, _ *none) (*none, error) {
		return a.done(ctx, "rollback", "", a.Core.Rollback(ctx))
	})
}

func (a *API) takeImport(ctx context.Context, id, bundle string) (int, error) {
	a.imports.Lock()
	list := a.imports.users
	valid := id != "" && id == a.imports.id
	if valid {
		a.imports.id, a.imports.users = "", nil
	}
	a.imports.Unlock()
	if !valid {
		return 0, errMissing
	}
	converted := make([]core.Imported, len(list))
	for i, u := range list {
		converted[i] = core.Imported{
			UserInput: core.UserInput{Nickname: u.Name, BundleID: bundle, Quota: u.Quota, Period: model.Once, Devices: 3, Expires: u.Expires},
			UUID:      u.UUID, Password: u.Password, Used: u.Used,
		}
	}
	return a.Core.Import(ctx, converted)
}

// files are the few requests that carry files instead of JSON.
func (a *API) files(mux *http.ServeMux) {
	handle := func(method, path string, need scope, handler func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(method+" "+Prefix+path, func(w http.ResponseWriter, r *http.Request) {
			x, err := a.identify(r, need)
			if err == nil {
				err = handler(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, x)))
			}
			if err != nil {
				problem := explain(err)
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(problem.Status)
				_ = json.NewEncoder(w).Encode(problem)
			}
		})
	}
	handle(http.MethodGet, "/files/backups/{name}", person, func(w http.ResponseWriter, r *http.Request) error {
		path, err := backup.Path(a.BackupDir(), r.PathValue("name"))
		if err != nil {
			return errMissing
		}
		return sendFile(w, r, path, r.PathValue("name"))
	})
	handle(http.MethodPost, "/files/restore", person, a.restore)
	handle(http.MethodPost, "/files/import", admin, a.readImport)
	handle(http.MethodGet, "/files/edge/{arch}", admin, a.sendEdgeBundle)
}

func sendFile(w http.ResponseWriter, r *http.Request, path, name string) error {
	file, err := os.Open(path)
	if err != nil {
		return errMissing
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", info.ModTime(), file)
	return nil
}

const maxBackup = 256 << 20

func (a *API) restore(w http.ResponseWriter, r *http.Request) error {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBackup))
	if err != nil {
		return backup.ErrDamaged
	}
	content, err := backup.Read(bytes.NewReader(data), r.Header.Get("X-Password"))
	if err != nil {
		return err
	}
	if err := backup.Restore(r.Context(), a.Core.Store, a.Dir, content); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	time.AfterFunc(500*time.Millisecond, a.Restart)
	return nil
}

func (a *API) readImport(w http.ResponseWriter, r *http.Request) error {
	file, err := os.CreateTemp("", "import-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = io.Copy(file, http.MaxBytesReader(w, r.Body, importer.MaxFile))
	if err := errors.Join(err, file.Close()); err != nil {
		return importer.ErrFile
	}
	list, err := importer.Read(r.Context(), file.Name(), time.Now())
	if err != nil {
		return err
	}
	preview := ImportPreview{ID: secret.Word(16), Users: list}
	a.imports.Lock()
	a.imports.id, a.imports.users = preview.ID, list
	a.imports.Unlock()
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(preview)
}

// sendEdgeBundle makes a new offline invitation together with its file.
func (a *API) sendEdgeBundle(w http.ResponseWriter, r *http.Request) error {
	arch := r.PathValue("arch")
	// Packing first shows errors before an invitation is spent.
	if _, err := a.Maker.Archive(r.Context(), arch); err != nil {
		return err
	}
	invitation, _, err := a.Exit.InviteOffline(r.Context())
	if err != nil {
		return err
	}
	a.audit(r.Context(), "edgeInvite", "")
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="rozaneh-edge-`+arch+`.tar.gz"`)
	return a.Maker.Bundle(r.Context(), w, arch, invitation)
}
