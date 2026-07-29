package run

import "io"

// limitedWriter caps how many bytes get written to an underlying log file.
// A runaway or misbehaving provider cannot fill the disk: once the cap is
// hit, further writes are silently dropped rather than growing the file
// forever.
type limitedWriter struct {
	w         io.Writer
	remaining int64
}

func newLimitedWriter(w io.Writer, max int64) io.Writer {
	if max <= 0 {
		return w
	}
	return &limitedWriter{w: w, remaining: max}
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.remaining <= 0 {
		return len(p), nil
	}
	if int64(len(p)) > l.remaining {
		n, err := l.w.Write(p[:l.remaining])
		l.remaining = 0
		if err != nil {
			return n, err
		}
		return len(p), nil
	}
	n, err := l.w.Write(p)
	l.remaining -= int64(n)
	return n, err
}
