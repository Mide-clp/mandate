package api

// Read only operations endpoints:
//
//	GET /api/ops/backup  the nightly backup's status: when the last one
//	                     finished, its size, its age and whether it is
//	                     stale. scripts/backup.sh writes the status file
//	                     into the workspace volume; the core only reads it.
//	GET /api/ops/loops   the loop_runs rows: when each scheduled pass last
//	                     started and finished, and the worker heartbeats.

import (
	"encoding/json"
	"net/http"
	"os"
	"time"
)

// BackupStaleAfter is the age past which the last backup counts as missed:
// a nightly job plus a day of slack.
const BackupStaleAfter = 36 * time.Hour

// backupStatusFile is where scripts/backup.sh leaves its status.
func backupStatusFile() string {
	if p := os.Getenv("MANDATE_RESEARCH_BACKUP_STATUS_FILE"); p != "" {
		return p
	}
	if ws := os.Getenv("MANDATE_RESEARCH_WORKSPACE"); ws != "" {
		return ws + "/backups/status.json"
	}
	return ""
}

// BackupStatus is the file scripts/backup.sh writes, plus what the core
// works out from it.
type BackupStatus struct {
	Present        bool       `json:"present"`
	OK             bool       `json:"ok"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	DumpFile       string     `json:"dump_file,omitempty"`
	DumpBytes      int64      `json:"dump_bytes,omitempty"`
	WorkspaceFile  string     `json:"workspace_file,omitempty"`
	WorkspaceBytes int64      `json:"workspace_bytes,omitempty"`
	TotalBytes     int64      `json:"total_bytes,omitempty"`
	Kept           int        `json:"kept,omitempty"`
	Error          string     `json:"error,omitempty"`
	AgeSeconds     *int64     `json:"age_seconds,omitempty"`
	Stale          bool       `json:"stale"`
	Note           string     `json:"note,omitempty"`
}

// ReadBackupStatus reads and judges the status file at path.
func ReadBackupStatus(path string, now time.Time) BackupStatus {
	if path == "" {
		return BackupStatus{Stale: true, Note: "no MANDATE_RESEARCH_WORKSPACE or MANDATE_RESEARCH_BACKUP_STATUS_FILE; backup status unknown"}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return BackupStatus{Stale: true, Note: "no backup has reported yet (scripts/backup.sh writes this file)"}
	}
	var st BackupStatus
	if err := json.Unmarshal(b, &st); err != nil {
		return BackupStatus{Stale: true, Note: "the backup status file is unreadable: " + err.Error()}
	}
	st.Present = true
	if st.FinishedAt != nil {
		age := int64(now.Sub(*st.FinishedAt).Seconds())
		st.AgeSeconds = &age
		st.Stale = now.Sub(*st.FinishedAt) > BackupStaleAfter
	} else {
		st.Stale = true
	}
	if !st.OK {
		st.Stale = true
	}
	return st
}

func (s *Server) opsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ops/backup", s.opsBackup)
	mux.HandleFunc("GET /api/ops/loops", s.opsLoops)
}

func (s *Server) opsBackup(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, ReadBackupStatus(backupStatusFile(), time.Now().UTC()))
}

func (s *Server) opsLoops(w http.ResponseWriter, r *http.Request) {
	rows, err := many(r.Context(), s.pool, `select name, last_started, last_finished, last_ok, last_error, runs, updated_at
		from loop_runs order by name`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rows)
}
