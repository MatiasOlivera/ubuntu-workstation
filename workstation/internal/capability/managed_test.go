package capability

import (
	"slices"
	"testing"
)

func TestManaged(t *testing.T) {
	got := Managed()
	cases := []struct {
		name string
		list []string
		want []string
	}{
		{
			name: "apt includes applications and support packages",
			list: got.Apt,
			want: []string{
				"build-essential", "code", "curl", "docker-ce", "ghostty",
				"handy", "orca-ide", "python3-pip", "ydotool", "zsh",
			},
		},
		{name: "snap", list: got.Snap, want: []string{"gitkraken"}},
		{
			name: "flatpak",
			list: got.Flatpak,
			want: []string{
				"com.discordapp.Discord", "com.getpostman.Postman",
				"com.obsproject.Studio", "com.obsproject.Studio.Plugin.MoveTransition",
				"md.obsidian.Obsidian",
			},
		},
		{
			name: "appimage",
			list: got.AppImage,
			want: []string{"AnythingLLMDesktop-Arm64.AppImage", "AnythingLLMDesktop.AppImage"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, name := range tc.want {
				if !slices.Contains(tc.list, name) {
					t.Errorf("Managed() %s: got %v, want %q included", tc.name, tc.list, name)
				}
			}
			if !slices.IsSorted(tc.list) {
				t.Errorf("Managed() %s: got %v, want sorted", tc.name, tc.list)
			}
			if len(slices.Compact(tc.list)) != len(tc.list) {
				t.Errorf("Managed() %s: got %v, want unique", tc.name, tc.list)
			}
		})
	}
}
