package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/XHR-CONSULTING/galley/internal/activity"
)

// activityLog returns the writes made through Galley on the cluster, newest first, filtered by ?who= ?method= ?q=
// ?failed=1 and bounded by ?from= ?to= (Unix milliseconds), ?limit= at most 500.
func (s *Server) activityLog(w http.ResponseWriter, r *http.Request) {
	c, ok := s.monitorCluster(w, r, s.activity != nil, "the activity log",
		"The activity log is off: set GALLEY_DATA_DIR, and keep activity out of GALLEY_DISABLED_FEATURES")
	if !ok {
		return
	}

	q := r.URL.Query()
	f := activity.Filter{Who: q.Get("who"), Method: q.Get("method"), Text: q.Get("q"), Failed: q.Get("failed") == "1", To: time.Now().UnixMilli() + 1}
	var err error
	if v := q.Get("from"); v != "" {
		f.From, err = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("to"); v != "" && err == nil {
		f.To, err = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("limit"); v != "" && err == nil {
		f.Limit, err = strconv.Atoi(v)
	}
	if err != nil || f.From < 0 || f.To <= f.From || f.Limit < 0 || f.Limit > 500 {
		writeError(w, http.StatusBadRequest, "from and to must be Unix milliseconds, from before to, and limit at most 500")
		return
	}
	res, err := s.activity.Query(c.ID, f)
	if err != nil {
		s.logger.Error("activity: read failed", "cluster", c.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "Cannot read the activity log")
		return
	}
	writeJSON(w, http.StatusOK, res)
}
