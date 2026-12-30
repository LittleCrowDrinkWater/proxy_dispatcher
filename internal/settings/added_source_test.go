package settings

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestAddedSourcesAreChecked(test *testing.T) {
	cases := map[string]struct {
		added    AddedSource
		expected error
	}{
		"address":            {AddedSource{Name: "airport", Kind: SourceKindAddress, Value: " https://example.com/sub?token=secret \n"}, nil},
		"address of a file":  {AddedSource{Name: "airport", Kind: SourceKindAddress, Value: "file:///C:/secret"}, ProblemAddressInvalid},
		"address without //": {AddedSource{Name: "airport", Kind: SourceKindAddress, Value: "example.com/secret"}, ProblemAddressInvalid},
		"relative path":      {AddedSource{Name: "airport", Kind: SourceKindFile, Value: `clash\secret.yaml`}, ProblemPathInvalid},
		"no links":           {AddedSource{Name: "airport", Kind: SourceKindLinks, Value: " \n "}, ProblemNoNodes},
		"client port":        {AddedSource{Name: "client", Kind: SourceKindLocalProxy, Value: "127.0.0.1:7890"}, nil},
		"client address":     {AddedSource{Name: "client", Kind: SourceKindLocalProxy, Value: "http://user:secret@127.0.0.1:7890"}, nil},
		"client no port":     {AddedSource{Name: "client", Kind: SourceKindLocalProxy, Value: "127.0.0.1"}, ProblemEndpointInvalid},
		"reserved name":      {AddedSource{Name: "Direct", Kind: SourceKindAddress, Value: "https://example.com/secret"}, ProblemSourceNameInvalid},
		"name with a slash":  {AddedSource{Name: "../a", Kind: SourceKindAddress, Value: "https://example.com/secret"}, ProblemSourceNameInvalid},
		"only in the file":   {AddedSource{Name: "ninja", Kind: SourceKindClient, Value: "secret"}, ProblemSourceKindInvalid},
	}
	for name, testCase := range cases {
		converted, err := testCase.added.Settings()
		if !errors.Is(err, testCase.expected) || err != nil && strings.Contains(err.Error(), "secret") {
			test.Errorf("%s: expected %v, got %v", name, testCase.expected, err)
		}
		if err == nil && converted.Kind() != testCase.added.Kind {
			test.Errorf("%s: became %+v", name, converted)
		}
	}
}

func TestAddedSourcesBecomeUsableSettings(test *testing.T) {
	links, err := AddedSource{Name: "links", Kind: SourceKindLinks, Value: "trojan://a\r\n\r\n ss://b "}.Settings()
	if err != nil || !slices.Equal(links.Links, []string{"trojan://a", "ss://b"}) || links.Exclude != defaultExclude {
		test.Errorf("unexpected links %+v, %v", links, err)
	}
	client, err := AddedSource{Name: "client", Kind: SourceKindLocalProxy, Value: "127.0.0.1:7890", BypassProcesses: []string{"client.exe"}}.Settings()
	if err != nil || client.Endpoint != "socks5://127.0.0.1:7890" || !slices.Equal(client.BypassProcesses, []string{"client.exe"}) || client.HasNodes() {
		test.Errorf("unexpected client %+v, %v", client, err)
	}
}
