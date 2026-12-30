package region

import "testing"

func TestRegionIsTakenFromTheExit(test *testing.T) {
	cases := map[string]string{
		"西班牙 ES 经台湾中转 02": "ES",
		"新加坡 03 | 台湾中转":   "SG",
		"专线 TW2":          "TW",
		"🇭🇰 01 IPLC":      "HK",
		"中国香港 02":         "HK",
		"CN2 GIA 香港":      "HK",
		"US01 x3":         "US",
		"AUS 01":          "",
		"BUS US 01":       "US",
		"印度尼西亚 1":         "ID",
		"韓國 1":            "KR",
		"united kingdom":  "GB",
		"Nigeria":         "NG",
		"ninja":           "",
		"":                "",
	}
	for name, expected := range cases {
		if code := Of(name); code != expected {
			test.Errorf("%q was taken for %q instead of %q", name, code, expected)
		}
	}
}
