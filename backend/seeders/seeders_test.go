package seeders

import "testing"

func TestByName(t *testing.T) {
	for _, name := range []string{"", DatabaseSeeder, UserSeeder, RoleSeeder} {
		fn, err := ByName(name)
		if err != nil || fn == nil {
			t.Fatalf("ByName(%q) err=%v nil=%v", name, err, fn == nil)
		}
	}
	if _, err := ByName("MissingSeeder"); err == nil {
		t.Fatal("unknown seeder accepted")
	}
}
