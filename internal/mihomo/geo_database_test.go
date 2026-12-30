package mihomo

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDownloadGeoDatabase(test *testing.T) {
	const content = "database"
	validChecksum := fmt.Sprintf("%x  geoip.metadb\n", sha256.Sum256([]byte(content)))
	cases := map[string]struct {
		checksum string
		status   int
		succeeds bool
	}{
		"valid":          {validChecksum, http.StatusOK, true},
		"wrong checksum": {strings.Repeat("0", 64), http.StatusOK, false},
		"empty checksum": {"", http.StatusOK, false},
		"server error":   {validChecksum, http.StatusNotFound, false},
	}
	for name, testCase := range cases {
		test.Run(name, func(test *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if strings.HasSuffix(request.URL.Path, ".sha256sum") {
					_, _ = writer.Write([]byte(testCase.checksum))
					return
				}
				writer.WriteHeader(testCase.status)
				_, _ = writer.Write([]byte(content))
			}))
			defer server.Close()
			dataDir := test.TempDir()
			err := DownloadGeoDatabase(test.Context(), server.URL+"/geoip.metadb", dataDir)
			if (err == nil) != testCase.succeeds || HasGeoDatabase(dataDir) != testCase.succeeds {
				test.Fatalf("unexpected result: error %v, database saved %v", err, HasGeoDatabase(dataDir))
			}
			entries, _ := os.ReadDir(dataDir)
			if !testCase.succeeds && len(entries) != 0 {
				test.Errorf("a failed download left files behind: %v", entries)
			}
		})
	}
}
