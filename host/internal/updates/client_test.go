package updates

import (
	"bytes"
	"io"
	"net/http"
	"testing"
)

type endless struct{}

func (endless) Read(buffer []byte) (int, error) { return len(buffer), nil }

func TestReceiveStopsPastTheLimit(t *testing.T) {
	for name, length := range map[string]int64{"announced": 1 << 40, "unannounced": -1} {
		response := &http.Response{StatusCode: http.StatusOK, ContentLength: length, Body: io.NopCloser(endless{})}
		var saved bytes.Buffer
		if err := receive(response, 10, &saved); err == nil || saved.Len() > 11 {
			t.Errorf("%s: kept %d bytes, %v", name, saved.Len(), err)
		}
	}
}
