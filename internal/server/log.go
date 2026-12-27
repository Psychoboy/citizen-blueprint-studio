package server

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
)

const logPart = 64 << 10

type logText struct {
	Text string `json:"text"`
	Next int64  `json:"next"`
	// Restart means the text replaces what the page shows.
	Restart bool `json:"restart"`
}

// showLog returns what was added to the log since from, straight from the file.
func (s *Server) showLog(w http.ResponseWriter, r *http.Request) {
	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	out, err := readLog(s.LogPath, from)
	if err != nil {
		err = errors.New("the log file could not be read")
	}
	reply(w, out, err)
}

func readLog(path string, from int64) (logText, error) {
	f, err := os.Open(path)
	if err != nil {
		return logText{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return logText{}, err
	}
	size := info.Size()
	restart := from <= 0 || from > size || size-from > logPart
	if restart {
		from = max(0, size-logPart)
	}
	raw := make([]byte, size-from)
	if _, err := io.ReadFull(io.NewSectionReader(f, from, size-from), raw); err != nil {
		return logText{}, err
	}
	if restart && from > 0 {
		_, raw, _ = bytes.Cut(raw, []byte("\n"))
	}
	return logText{string(raw), size, restart}, nil
}
