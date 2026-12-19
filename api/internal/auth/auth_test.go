package auth

import "testing"

func TestCan(t *testing.T) {
	anon := User{}
	std := User{ID: 2, Username: "bob"}
	adm := User{ID: 3, Username: "ann", IsAdmin: true}
	cases := []struct {
		a                Action
		anon, std, admin bool
	}{
		{PrintedWrite, false, true, true},
		{TagsWrite, false, true, true},
		{SelfWrite, false, true, true},
		{ModelWrite, false, false, true},
		{MissingWrite, false, false, true},
		{ScanStart, false, false, true},
		{LibraryWrite, false, false, true},
		{SettingsWrite, false, false, true},
		{SettingsRead, false, false, true},
		{UsersRead, false, false, true},
		{UsersWrite, false, false, true},
	}
	for _, c := range cases {
		for name, got := range map[string]bool{"anon": Can(anon, c.a, nil), "std": Can(std, c.a, nil), "admin": Can(adm, c.a, nil)} {
			want := map[string]bool{"anon": c.anon, "std": c.std, "admin": c.admin}[name]
			if got != want {
				t.Errorf("Can(%s, %s) = %v, want %v", name, c.a, got, want)
			}
		}
	}
}

func TestAdminFlagWithoutIDIsAnonymous(t *testing.T) {
	if Can(User{IsAdmin: true}, ModelWrite, nil) {
		t.Error("zero-ID admin must not pass")
	}
}
