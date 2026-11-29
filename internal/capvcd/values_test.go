package capvcd

import "testing"

func TestUpgradeValues(t *testing.T) {
	tests := []struct {
		version string
		want    string
		wantErr bool
	}{
		{version: "7.5.0", want: ""},
		{version: "9.4.0", want: ""},
		{version: "v9.4.9", want: ""},
		{version: "9.5.0", want: unsolicitedArpValues},
		{version: "9.5.0-rc.1", want: unsolicitedArpValues},
		{version: "9.6.0", want: unsolicitedArpValues},
		{version: "9.6.1-1ede3752193a", want: unsolicitedArpValues},
		{version: "10.0.0", want: unsolicitedArpValues},
		{version: "", wantErr: true},
		{version: "latest", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.version, func(t *testing.T) {
			got, err := UpgradeValues(tc.version)
			if (err != nil) != tc.wantErr {
				t.Fatalf("got error %v, want error: %t", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}
