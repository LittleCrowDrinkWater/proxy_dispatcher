package settings

import "testing"

func TestQuotesAroundACopiedPathAreRemoved(test *testing.T) {
	converted, err := AddedSource{Name: "airport", Kind: SourceKindFile, Value: `"D:\clash files\a.yaml"`}.Settings()
	if err != nil || converted.Path != `D:\clash files\a.yaml` {
		test.Errorf("unexpected path %q, %v", converted.Path, err)
	}
}
