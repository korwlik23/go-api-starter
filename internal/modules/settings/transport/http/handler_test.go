package http

import (
	"encoding/json"
	"testing"

	settingsdomain "github.com/korwlik23/go-api-starter/internal/modules/settings/domain"
)

func TestSettingResponsesUseContractFieldNames(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{
			name: "list",
			got:  settingListResponse([]settingsdomain.Setting{{Key: "site.theme", Value: "aurora", Version: 3}}),
			want: `{"items":[{"key":"site.theme","value":"aurora","version":3}]}`,
		},
		{name: "empty list", got: settingListResponse(nil), want: `{"items":[]}`},
		{
			name: "update",
			got:  settingResponse(settingsdomain.Setting{Key: "site.theme", Value: "swiss", Version: 4}),
			want: `{"key":"site.theme","value":"swiss","version":4}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := json.Marshal(tc.got)
			if err != nil {
				t.Fatal(err)
			}
			if string(encoded) != tc.want {
				t.Fatalf("body = %s, want %s", encoded, tc.want)
			}
		})
	}
}
